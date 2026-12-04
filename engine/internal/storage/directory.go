package storage

import (
	"io"
	"jetfxp/server/internal/policy"
	"os"
	"path"
	"strings"
	"sync"
)

// Directory is a bounded, sequential policy-filtered directory snapshot stream.
// Names may change during enumeration; each returned object is re-opened through
// the same root-relative, no-reparse backend as file transfers.
type Directory struct {
	mu             sync.Mutex
	fs             *FS
	h              *os.File
	m              *mounted
	rel, virtual   string
	virtualEntries []os.FileInfo
	shadow         map[string]bool
	offset         int64
	closed         bool
}

func (f *FS) Directory(p string) (*Directory, error) {
	m, r, v, err := f.resolve(p)
	if err != nil {
		return nil, err
	}
	if err = f.check(v, "list"); err != nil {
		return nil, err
	}
	h, err := m.b.open(r, os.O_RDONLY, 0)
	if err != nil {
		return nil, safe(err)
	}
	d := &Directory{fs: f, h: h, m: m, rel: r, virtual: v, shadow: map[string]bool{}}
	for _, mount := range f.mounts {
		if mount.VirtualPath == "/" || !strings.EqualFold(path.Dir(mount.VirtualPath), v) {
			continue
		}
		name := path.Base(mount.VirtualPath)
		d.shadow[strings.ToLower(name)] = true
		if f.check(mount.VirtualPath, "list") != nil {
			continue
		}
		st, e := mount.b.f.Stat()
		if e != nil {
			h.Close()
			return nil, safe(e)
		}
		d.virtualEntries = append(d.virtualEntries, virtualInfo{st, name})
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed || len(f.directories) >= 128 {
		h.Close()
		return nil, os.ErrPermission
	}
	f.directories[d] = true
	return d, nil
}
func (d *Directory) Readdir(count int) ([]os.FileInfo, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.read(count)
}
func (d *Directory) read(count int) ([]os.FileInfo, error) {
	if d.closed {
		return nil, os.ErrClosed
	}
	count = min(max(count, 1), 128)
	result := make([]os.FileInfo, 0, count)
	for len(result) < count {
		if err := d.fs.Ctx.Err(); err != nil {
			return result, err
		}
		if len(d.virtualEntries) > 0 {
			result = append(result, d.virtualEntries[0])
			d.virtualEntries = d.virtualEntries[1:]
			continue
		}
		entries, err := d.h.Readdir(count - len(result))
		for _, entry := range entries {
			name := entry.Name()
			child := path.Join(d.virtual, name)
			if d.shadow[strings.ToLower(name)] {
				continue
			}
			if _, e := policy.Path("/", child); e != nil || d.fs.check(child, "list") != nil {
				continue
			}
			f, e := d.m.b.open(path.Join(d.rel, name), os.O_RDONLY, 0)
			if e != nil {
				continue
			}
			st, e := f.Stat()
			f.Close()
			if e == nil {
				result = append(result, virtualInfo{st, name})
			}
		}
		if err != nil {
			return result, err
		}
	}
	return result, nil
}
func (d *Directory) ListAt(dst []os.FileInfo, offset int64) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if offset != d.offset {
		return 0, os.ErrInvalid
	}
	rows, err := d.read(len(dst))
	n := copy(dst, rows)
	d.offset += int64(n)
	return n, err
}
func (d *Directory) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	err := d.h.Close()
	d.mu.Unlock()
	d.fs.mu.Lock()
	delete(d.fs.directories, d)
	d.fs.mu.Unlock()
	return err
}

// Convenience for local callers; wire protocols consume Directory in pages.
func (f *FS) ReadDir(p string) ([]os.FileInfo, error) {
	d, err := f.Directory(p)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	var result []os.FileInfo
	for {
		rows, err := d.Readdir(128)
		result = append(result, rows...)
		if err == io.EOF {
			return result, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
