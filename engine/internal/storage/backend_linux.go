package storage

import (
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type backend struct{ f *os.File }

func openBackend(p string) (*backend, error) {
	fd, e := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if e != nil {
		return nil, e
	}
	defer unix.Close(fd)
	n, e := unix.Openat2(fd, strings.TrimPrefix(filepath.Clean(p), "/"), &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS})
	if e != nil {
		return nil, e
	}
	return &backend{os.NewFile(uintptr(n), p)}, nil
}
func (b *backend) close() error { return b.f.Close() }
func (b *backend) open(rel string, flags int, mode os.FileMode) (*os.File, error) {
	fd, e := unix.Openat2(int(b.f.Fd()), rel, &unix.OpenHow{Flags: uint64(flags | unix.O_CLOEXEC | unix.O_NOFOLLOW), Mode: func() uint64 {
		if flags&os.O_CREATE != 0 {
			return uint64(mode.Perm())
		}
		return 0
	}(), Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_MAGICLINKS})
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), rel)
	var st unix.Stat_t
	if e = unix.Fstat(fd, &st); e != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR && (st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink > 1) {
		f.Close()
		return nil, os.ErrPermission
	}
	return f, nil
}
func (b *backend) parent(rel string) (*os.File, string, error) {
	f, e := b.open(filepath.Dir(rel), os.O_RDONLY, 0)
	return f, filepath.Base(rel), e
}
func (b *backend) mkdir(rel string) error {
	f, n, e := b.parent(rel)
	if e != nil {
		return e
	}
	defer f.Close()
	return unix.Mkdirat(int(f.Fd()), n, 0750)
}
func (b *backend) remove(rel string, dir bool) error {
	f, n, e := b.parent(rel)
	if e != nil {
		return e
	}
	defer f.Close()
	target, e := b.open(rel, os.O_RDONLY, 0)
	if e != nil {
		return e
	}
	defer target.Close()
	flags := 0
	if dir {
		flags = unix.AT_REMOVEDIR
	}
	return unix.Unlinkat(int(f.Fd()), n, flags)
}
func (b *backend) rename(src, dst string, overwrite bool) error {
	f, n, e := b.parent(src)
	if e != nil {
		return e
	}
	defer f.Close()
	g, m, e := b.parent(dst)
	if e != nil {
		return e
	}
	defer g.Close()
	flags := uint(0)
	if !overwrite {
		flags = unix.RENAME_NOREPLACE
	}
	return unix.Renameat2(int(f.Fd()), n, int(g.Fd()), m, flags)
}
func setTimes(f *os.File, at, mt time.Time) error {
	ts := []unix.Timeval{unix.NsecToTimeval(at.UnixNano()), unix.NsecToTimeval(mt.UnixNano())}
	return unix.Futimes(int(f.Fd()), ts)
}
