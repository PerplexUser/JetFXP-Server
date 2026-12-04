package platform

import (
	"errors"
	"golang.org/x/sys/unix"
	"net"
	"os"
	"path/filepath"
)

func SecureDir(dir string) error { return os.Chmod(dir, 0700) }
func Lock(dir string) (func(), error) {
	f, e := os.OpenFile(filepath.Join(dir, "state.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); e != nil {
		f.Close()
		return nil, errors.New("another engine owns this data directory")
	}
	return func() { f.Close() }, nil
}
func Protect(b []byte) ([]byte, error)   { return b, nil }
func Unprotect(b []byte) ([]byte, error) { return b, nil }
func ListenIPC(dir, id string) (net.Listener, error) {
	p := filepath.Join(dir, "admin.sock")
	os.Remove(p)
	l, e := net.Listen("unix", p)
	if e == nil {
		e = os.Chmod(p, 0600)
	}
	return l, e
}
func ValidateIPC(c net.Conn) error { return nil }

func SetOperator(s string) error { return nil }
