package storage

import (
	"context"
	"errors"
	"fmt"
	"github.com/spf13/afero"
	"io"
	"jetfxp/server/internal/activity"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/limits"
	"jetfxp/server/internal/policy"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrQuota = errors.New("storage quota exceeded")
var ErrDiskFull = errors.New("storage volume is full")

type mounted struct {
	config.Mount
	b *backend
}
type quota struct {
	mu    sync.Mutex
	used  int64
	last  time.Time
	roots string
}
type Manager struct {
	Limits *limits.Manager
	Hub    *activity.Hub
	mu     sync.Mutex
	quotas map[string]*quota
}

func NewManager(l *limits.Manager, h *activity.Hub) *Manager {
	return &Manager{Limits: l, Hub: h, quotas: map[string]*quota{}}
}

type FS struct {
	C           config.Config
	U           config.User
	M           *Manager
	SID         string
	Ctx         context.Context
	mounts      []mounted
	mu          sync.Mutex
	files       map[*File]bool
	closed      bool
	directories map[*Directory]bool
}

func New(c config.Config, u config.User, m *Manager, sid string, ctx context.Context) (*FS, error) {
	f := &FS{C: c, U: u, M: m, SID: sid, Ctx: ctx, files: map[*File]bool{}, directories: map[*Directory]bool{}}
	for _, mount := range u.Mounts {
		b, e := openBackend(mount.PhysicalRoot)
		if e != nil {
			f.Close()
			return nil, fmt.Errorf("share unavailable for account %s", u.Login)
		}
		f.mounts = append(f.mounts, mounted{mount, b})
	}
	sort.Slice(f.mounts, func(i, j int) bool { return len(f.mounts[i].VirtualPath) > len(f.mounts[j].VirtualPath) })
	return f, nil
}
func (f *FS) Close() {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return
	}
	f.closed = true
	dirs := make([]*Directory, 0, len(f.directories))
	for dir := range f.directories {
		dirs = append(dirs, dir)
	}
	files := make([]*File, 0, len(f.files))
	for file := range f.files {
		files = append(files, file)
	}
	f.mu.Unlock()
	for _, file := range files {
		file.TransferError(context.Canceled)
		_ = file.Close()
	}
	for _, dir := range dirs {
		_ = dir.Close()
	}
	for _, m := range f.mounts {
		m.b.close()
	}
}
func ValidateRoots(c config.Config, protected ...string) error {
	for _, u := range c.Users {
		for _, m := range u.Mounts {
			p := strings.ToLower(filepath.Clean(m.PhysicalRoot))
			for _, q := range protected {
				q = strings.ToLower(filepath.Clean(q))
				sep := string(os.PathSeparator)
				if p == q || strings.HasPrefix(p, q+sep) || strings.HasPrefix(q, p+sep) {
					return errors.New("share overlaps protected application/data paths")
				}
			}
			b, e := openBackend(m.PhysicalRoot)
			if e != nil {
				return fmt.Errorf("share root is not an accessible local directory: %s", u.Login)
			}
			b.close()
		}
	}
	return nil
}
func (f *FS) resolve(p string) (*mounted, string, string, error) {
	v, e := policy.Path("/", p)
	if e != nil {
		return nil, "", "", e
	}
	for i := range f.mounts {
		m := &f.mounts[i]
		low, mp := strings.ToLower(v), strings.ToLower(m.VirtualPath)
		if mp == "/" || low == mp || strings.HasPrefix(low, mp+"/") {
			rel := strings.TrimPrefix(v[len(m.VirtualPath):], "/")
			if m.VirtualPath == "/" {
				rel = strings.TrimPrefix(v, "/")
			}
			if rel == "" {
				rel = "."
			}
			return m, rel, v, nil
		}
	}
	return nil, "", "", os.ErrPermission
}
func (f *FS) check(p, right string) error { return policy.Check(f.C, f.U, p, right) }
func (f *FS) key(m *mounted, rel string) string {
	return strings.ToLower(filepath.Join(m.PhysicalRoot, filepath.FromSlash(rel)))
}
func (f *FS) Name() string { return "JetFXP isolated storage" }
func safe(e error) error {
	if e == nil {
		return nil
	}
	if errors.Is(e, ErrQuota) {
		return ErrQuota
	}
	if errors.Is(e, ErrDiskFull) || diskFull(e) {
		return ErrDiskFull
	}
	if os.IsNotExist(e) {
		return os.ErrNotExist
	}
	if os.IsExist(e) {
		return os.ErrExist
	}
	return os.ErrPermission
}
func (f *FS) Stat(p string) (os.FileInfo, error) {
	m, r, v, e := f.resolve(p)
	if e != nil {
		return nil, e
	}
	if e = f.check(v, "list"); e != nil {
		return nil, e
	}
	h, e := m.b.open(r, os.O_RDONLY, 0)
	if e != nil {
		return nil, safe(e)
	}
	defer h.Close()
	st, e := h.Stat()
	return virtualInfo{st, path.Base(v)}, safe(e)
}

type virtualInfo struct {
	os.FileInfo
	name string
}

func (v virtualInfo) Name() string { return v.name }
func (f *FS) Create(p string) (afero.File, error) {
	return f.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
}
func (f *FS) Open(p string) (afero.File, error) { return f.OpenFile(p, os.O_RDONLY, 0) }
func (f *FS) OpenFile(p string, flags int, perm os.FileMode) (afero.File, error) {
	return f.open(p, flags, 0, false)
}
func (f *FS) Transfer(p string, flags int, offset int64) (*File, error) {
	return f.open(p, flags, offset, true)
}
func (f *FS) open(p string, flags int, offset int64, transfer bool) (*File, error) {
	m, r, v, e := f.resolve(p)
	if e != nil {
		return nil, e
	}
	if offset < 0 {
		return nil, os.ErrInvalid
	}
	writing := flags&(os.O_WRONLY|os.O_RDWR) != 0
	var unlock func()
	if writing {
		if r == "." {
			return nil, os.ErrPermission
		}
		unlock, e = f.M.Limits.Lock(f.key(m, r))
		if e != nil {
			return nil, e
		}
	}
	ok := false
	defer func() {
		if !ok && unlock != nil {
			unlock()
		}
	}()
	var q *quota
	if writing && f.U.QuotaMiB > 0 {
		q = f.quota()
		q.mu.Lock()
		defer q.mu.Unlock()
		if e = f.reconcile(q, true); e != nil {
			return nil, safe(e)
		}
	}
	existing, e := m.b.open(r, os.O_RDONLY, 0)
	exists := e == nil
	var size int64
	var dir bool
	if exists {
		st, se := existing.Stat()
		existing.Close()
		if se != nil {
			return nil, safe(se)
		}
		size = st.Size()
		dir = st.IsDir()
	} else if !os.IsNotExist(e) {
		return nil, safe(e)
	}
	right := "read"
	if writing {
		right = "write"
		if exists {
			right = "overwrite"
			if flags&os.O_APPEND != 0 {
				right = "append"
			}
		}
	} else if dir {
		right = "list"
	}
	if e = f.check(v, right); e != nil {
		return nil, e
	}
	if flags&os.O_RDWR != 0 {
		if e = f.check(v, "read"); e != nil {
			return nil, e
		}
	}
	if writing && dir {
		return nil, os.ErrPermission
	}
	if offset > size {
		return nil, os.ErrInvalid
	}
	if flags&os.O_EXCL != 0 && exists {
		return nil, os.ErrExist
	}
	var done func()
	if transfer {
		done, e = f.M.Limits.Transfer(f.C.Limits.MaxTransfers)
		if e != nil {
			return nil, e
		}
	}
	defer func() {
		if !ok && done != nil {
			done()
		}
	}()
	if writing && !exists && flags&os.O_CREATE != 0 {
		flags |= os.O_EXCL
	}
	h, e := m.b.open(r, flags&^(os.O_TRUNC|os.O_APPEND), 0600)
	if e != nil {
		return nil, safe(e)
	}
	if writing && flags&os.O_TRUNC != 0 {
		if e = h.Truncate(0); e != nil {
			h.Close()
			return nil, safe(e)
		}
		if q != nil {
			q.used -= size
		}
		size = 0
	}
	if flags&os.O_APPEND != 0 {
		offset = size
	}
	if _, e = h.Seek(offset, io.SeekStart); e != nil {
		h.Close()
		return nil, safe(e)
	}
	file := &File{File: h, fs: f, name: v, writing: writing, unlock: unlock, done: done, mount: m, rel: r, transfer: transfer, appendMode: flags&os.O_APPEND != 0}
	file.ctx, file.cancel = context.WithCancel(f.Ctx)
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		file.cancel()
		h.Close()
		return nil, os.ErrClosed
	}
	f.files[file] = true
	f.mu.Unlock()
	if transfer {
		tid := config.ID()
		file.transferID = tid
		f.M.Hub.Update(f.SID, func(s *activity.Session) {
			s.TransferID = tid
			s.Path = v
			s.Bytes = 0
			s.Direction = "Download"
			if writing {
				s.Direction = "Upload"
			}
		})
		f.M.Hub.Log("Info", "TransferStarted", f.SID, f.U.Login, "", v)
	}
	file.progress()
	ok = true
	return file, nil
}

type File struct {
	*os.File
	fs           *FS
	name         string
	writing      bool
	unlock, done func()
	mount        *mounted
	rel          string
	mu           sync.Mutex
	closed       bool
	failed       error
	transfer     bool
	appendMode   bool
	ioMu         sync.Mutex
	ctx          context.Context
	cancel       context.CancelFunc
	timer        *time.Timer
	waiting      int
	transferID   string
}

func (f *File) Name() string { return f.name }
func (f *File) TransferError(e error) {
	if e != nil && e != io.EOF {
		f.mu.Lock()
		if f.failed == nil {
			f.failed = e
		}
		f.mu.Unlock()
	}
}
func (f *File) progress() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed || !f.transfer {
		return
	}
	timeout := time.Duration(f.fs.C.Limits.TransferSeconds) * time.Second
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	if f.timer == nil {
		f.timer = time.AfterFunc(timeout, f.stalled)
	} else {
		f.timer.Reset(timeout)
	}
}
func (f *File) stalled() {
	f.mu.Lock()
	if f.closed || f.waiting > 0 {
		f.mu.Unlock()
		return
	}
	f.failed = errors.New("transfer made no progress within the configured timeout")
	f.mu.Unlock()
	f.cancel()
	f.fs.M.Hub.Log("Warning", "TransferTimeout", f.fs.SID, f.fs.U.Login, "", f.name)
	// Closing the protocol session releases blocked SSH/network writes too.
	f.fs.M.Hub.Disconnect(f.fs.SID, false)
	_ = f.Close()
}
func (f *File) wait(n int) error {
	f.mu.Lock()
	f.waiting++
	if f.timer != nil {
		f.timer.Stop()
	}
	f.mu.Unlock()
	e := f.fs.M.Limits.Wait(f.ctx, f.fs.U.ID, n, f.fs.C.Limits.RateKiB, f.fs.U.RateKiB)
	f.mu.Lock()
	f.waiting--
	f.mu.Unlock()
	f.progress()
	return e
}
func (f *File) Read(p []byte) (int, error) { return f.read(p, -1) }
func (f *File) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		f.TransferError(os.ErrInvalid)
		return 0, os.ErrInvalid
	}
	n, err := f.read(p, off)
	if n < len(p) && err == nil {
		err = io.EOF
	}
	return n, err
}
func (f *File) read(p []byte, off int64) (n int, err error) {
	f.ioMu.Lock()
	defer f.ioMu.Unlock()
	defer func() { f.TransferError(err) }()
	if len(p) > 128*1024 {
		p = p[:128*1024]
	}
	st, err := f.File.Stat()
	if err != nil {
		return 0, safe(err)
	}
	pos := off
	if pos < 0 {
		pos, err = f.File.Seek(0, io.SeekCurrent)
		if err != nil {
			return 0, err
		}
	}
	if pos >= st.Size() {
		return 0, io.EOF
	}
	p = p[:min(int64(len(p)), st.Size()-pos)]
	if err = f.wait(len(p)); err != nil {
		return 0, err
	}
	if off < 0 {
		n, err = f.File.Read(p)
	} else {
		n, err = f.File.ReadAt(p, off)
	}
	if n > 0 {
		f.progress()
		if f.transfer {
			f.fs.M.Hub.AddBytes(f.fs.SID, int64(n), false)
		}
	}
	return n, err
}
func (f *File) Write(p []byte) (int, error)              { return f.write(p, -1, false) }
func (f *File) WriteAt(p []byte, off int64) (int, error) { return f.write(p, off, true) }
func (f *File) write(p []byte, off int64, at bool) (n int, err error) {
	f.ioMu.Lock()
	defer f.ioMu.Unlock()
	defer func() { f.TransferError(err) }()
	if !f.writing {
		return 0, os.ErrPermission
	}
	if at && off < 0 || off > 1<<62-int64(len(p)) {
		return 0, os.ErrInvalid
	}
	if err = f.wait(len(p)); err != nil {
		return 0, err
	}
	var q *quota
	if f.fs.U.QuotaMiB > 0 {
		q = f.fs.quota()
		q.mu.Lock()
		defer q.mu.Unlock()
		if err = f.fs.reconcile(q, false); err != nil {
			return 0, safe(err)
		}
	}
	st, err := f.File.Stat()
	if err != nil {
		return 0, safe(err)
	}
	if f.appendMode {
		off = st.Size()
	} else if !at {
		off, err = f.File.Seek(0, io.SeekCurrent)
		if err != nil {
			return 0, err
		}
	}
	if off > st.Size() {
		return 0, os.ErrInvalid
	}
	delta := max(int64(0), off+int64(len(p))-st.Size())
	if q != nil && q.used+delta > f.fs.U.QuotaMiB*1024*1024 {
		return 0, ErrQuota
	}
	// Reservation is held until the actual (possibly partial) write is accounted.
	n, err = f.File.WriteAt(p, off)
	if !at {
		if _, seekErr := f.File.Seek(off+int64(n), io.SeekStart); err == nil {
			err = seekErr
		}
	}
	if q != nil {
		q.used += max(int64(0), off+int64(n)-st.Size())
	}
	if n > 0 {
		f.progress()
		if f.transfer {
			f.fs.M.Hub.AddBytes(f.fs.SID, int64(n), true)
		}
	}
	return n, safe(err)
}
func (f *File) Close() error {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return nil
	}
	f.closed = true
	if f.timer != nil {
		f.timer.Stop()
	}
	f.mu.Unlock()
	f.cancel() // Release throttled IO before waiting for the in-flight operation.
	f.ioMu.Lock()
	var err error
	if f.writing {
		err = f.File.Sync()
	}
	if ce := f.File.Close(); err == nil {
		err = ce
	}
	f.ioMu.Unlock()
	if f.unlock != nil {
		f.unlock()
	}
	if f.done != nil {
		f.done()
	}
	f.mu.Lock()
	failed := f.failed
	f.mu.Unlock()
	if err == nil {
		err = failed
	}
	if f.transfer {
		event, level := "TransferCompleted", "Info"
		if err != nil || failed != nil || f.fs.Ctx.Err() != nil {
			event, level = "TransferFailed", "Warning"
		}
		f.fs.M.Hub.LogTransfer(level, event, f.fs.SID, f.fs.U.Login, f.name, f.transferID)
		f.fs.M.Hub.Update(f.fs.SID, func(s *activity.Session) {
			if s.TransferID == f.transferID {
				s.TransferID = ""
				s.Direction = ""
			}
		})
	}
	f.fs.mu.Lock()
	delete(f.fs.files, f)
	f.fs.mu.Unlock()
	return safe(err)
}
func (f *File) Readdir(n int) ([]os.FileInfo, error) { return f.File.Readdir(n) }
func (f *File) Readdirnames(n int) ([]string, error) { return f.File.Readdirnames(n) }
func (f *File) WriteString(s string) (int, error)    { return f.Write([]byte(s)) }
func (f *FS) scan() (int64, error) {
	var total int64
	var walk func(*backend, string) error
	walk = func(b *backend, p string) error {
		h, e := b.open(p, os.O_RDONLY, 0)
		if e != nil {
			return e
		}
		st, e := h.Stat()
		if e != nil {
			h.Close()
			return e
		}
		if !st.IsDir() {
			total += st.Size()
			h.Close()
			return nil
		}
		defer h.Close()
		if strings.Count(p, "/") > 256 {
			return errors.New("directory nesting exceeds quota scan limit")
		}
		for {
			entries, readErr := h.Readdir(128)
			for _, x := range entries {
				if e = walk(b, path.Join(p, x.Name())); e != nil {
					return e
				}
			}
			if readErr == io.EOF {
				return nil
			}
			if readErr != nil {
				return readErr
			}
		}
	}
	for _, m := range f.mounts {
		if e := walk(m.b, "."); e != nil {
			return 0, e
		}
	}
	return total, nil
}
func (f *FS) Mkdir(p string, perm os.FileMode) error {
	m, r, v, e := f.resolve(p)
	if e != nil {
		return e
	}
	if r == "." {
		return os.ErrPermission
	}
	if e = f.check(v, "createDirectory"); e != nil {
		return e
	}
	return safe(m.b.mkdir(r))
}
func (f *FS) MkdirAll(p string, perm os.FileMode) error {
	return errors.New("recursive creation unsupported")
}
func (f *FS) Remove(p string) error    { return f.remove(p, false) }
func (f *FS) RemoveDir(p string) error { return f.remove(p, true) }
func (f *FS) remove(p string, dir bool) error {
	m, r, v, e := f.resolve(p)
	if e != nil {
		return e
	}
	if r == "." {
		return os.ErrPermission
	}
	right := "delete"
	if dir {
		right = "removeDirectory"
	}
	if e = f.check(v, right); e != nil {
		return e
	}
	unlock, e := f.M.Limits.Lock(f.key(m, r))
	if e != nil {
		return e
	}
	defer unlock()
	defer f.invalidateQuota()()
	return safe(m.b.remove(r, dir))
}
func (f *FS) RemoveAll(p string) error { return errors.New("recursive deletion unsupported") }
func (f *FS) Rename(a, b string) error { return f.Move(a, b, true) }
func (f *FS) Move(a, b string, overwrite bool) error {
	m, r, v, e := f.resolve(a)
	if e != nil {
		return e
	}
	n, s, w, e := f.resolve(b)
	if e != nil {
		return e
	}
	if m != n || r == "." || s == "." {
		return os.ErrPermission
	}
	for _, q := range []struct{ p, r string }{{v, "rename"}, {w, "write"}} {
		if e = f.check(q.p, q.r); e != nil {
			return e
		}
	}
	unlock, e := f.M.Limits.Lock(f.key(m, r), f.key(n, s))
	if e != nil {
		return e
	}
	defer unlock()
	src, e := m.b.open(r, os.O_RDONLY, 0)
	if e != nil {
		return safe(e)
	}
	src.Close()
	dst, e := n.b.open(s, os.O_RDONLY, 0)
	if e == nil {
		dst.Close()
		if !overwrite {
			return os.ErrExist
		}
		if e = f.check(w, "overwrite"); e != nil {
			return e
		}
	} else if !os.IsNotExist(e) {
		return safe(e)
	}
	defer f.invalidateQuota()()
	return safe(m.b.rename(r, s, overwrite))
}
func (f *FS) Chmod(p string, m os.FileMode) error {
	return errors.New("POSIX permissions unsupported on Windows")
}
func (f *FS) Chown(p string, uid, gid int) error { return os.ErrPermission }
func (f *FS) Chtimes(p string, at, mt time.Time) error {
	m, r, v, e := f.resolve(p)
	if e != nil {
		return e
	}
	if e = f.check(v, "setTimestamps"); e != nil {
		return e
	}
	h, e := m.b.open(r, os.O_RDWR, 0)
	if e != nil {
		return safe(e)
	}
	defer h.Close()
	return safe(setTimes(h, at, mt))
}
