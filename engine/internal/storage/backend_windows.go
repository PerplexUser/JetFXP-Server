package storage

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

type backend struct{ f *os.File }

func ntOpen(root windows.Handle, name string, access, disposition, options uint32) (*os.File, error) {
	n, e := windows.NewNTUnicodeString(name)
	if e != nil {
		return nil, e
	}
	oa := windows.OBJECT_ATTRIBUTES{RootDirectory: root, ObjectName: n, Attributes: windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE}
	oa.Length = uint32(unsafe.Sizeof(oa))
	var h windows.Handle
	e = windows.NtCreateFile(&h, access|windows.SYNCHRONIZE, &oa, &windows.IO_STATUS_BLOCK{}, nil, windows.FILE_ATTRIBUTE_NORMAL, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, disposition, options|windows.FILE_SYNCHRONOUS_IO_NONALERT|windows.FILE_OPEN_REPARSE_POINT, 0, 0)
	if e != nil {
		if e == windows.STATUS_OBJECT_NAME_NOT_FOUND || e == windows.STATUS_OBJECT_PATH_NOT_FOUND {
			return nil, os.ErrNotExist
		}
		if e == windows.STATUS_OBJECT_NAME_COLLISION {
			return nil, os.ErrExist
		}
		return nil, os.ErrPermission
	}
	var st windows.ByHandleFileInformation
	if e = windows.GetFileInformationByHandle(h, &st); e != nil || st.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || st.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 && st.NumberOfLinks > 1 {
		windows.CloseHandle(h)
		return nil, os.ErrPermission
	}
	return os.NewFile(uintptr(h), name), nil
}
func openBackend(p string) (*backend, error) {
	p = filepath.Clean(p)
	if strings.HasPrefix(p, `\\`) || len(filepath.VolumeName(p)) != 2 {
		return nil, os.ErrPermission
	}
	vol, _ := windows.UTF16PtrFromString(filepath.VolumeName(p) + `\`)
	fs := make([]uint16, 64)
	if e := windows.GetVolumeInformation(vol, nil, 0, nil, nil, nil, &fs[0], uint32(len(fs))); e != nil || windows.UTF16ToString(fs) != "NTFS" {
		return nil, os.ErrPermission
	}
	f, e := ntOpen(0, `\??\`+p, windows.FILE_GENERIC_READ, windows.FILE_OPEN, windows.FILE_DIRECTORY_FILE)
	if e != nil {
		return nil, e
	}
	return &backend{f}, nil
}
func (b *backend) close() error { return b.f.Close() }
func (b *backend) open(rel string, flags int, mode os.FileMode) (*os.File, error) {
	access := uint32(windows.FILE_GENERIC_READ)
	if flags&(os.O_WRONLY|os.O_RDWR) != 0 {
		access |= windows.FILE_GENERIC_WRITE
	}
	disposition := uint32(windows.FILE_OPEN)
	if flags&os.O_CREATE != 0 {
		disposition = windows.FILE_OPEN_IF
		if flags&os.O_EXCL != 0 {
			disposition = windows.FILE_CREATE
		}
	}
	f, e := ntOpen(windows.Handle(b.f.Fd()), filepath.FromSlash(rel), access, disposition, 0)
	if e != nil {
		return nil, e
	}
	return f, nil
}
func (b *backend) mkdir(rel string) error {
	f, e := ntOpen(windows.Handle(b.f.Fd()), filepath.FromSlash(rel), windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE, windows.FILE_CREATE, windows.FILE_DIRECTORY_FILE)
	if e == nil {
		return f.Close()
	}
	return e
}
func (b *backend) remove(rel string, dir bool) error {
	options := uint32(windows.FILE_NON_DIRECTORY_FILE)
	if dir {
		options = windows.FILE_DIRECTORY_FILE
	}
	f, e := ntOpen(windows.Handle(b.f.Fd()), filepath.FromSlash(rel), windows.DELETE|windows.FILE_READ_ATTRIBUTES, windows.FILE_OPEN, options)
	if e != nil {
		return e
	}
	defer f.Close()
	yes := byte(1)
	return windows.SetFileInformationByHandle(windows.Handle(f.Fd()), windows.FileDispositionInfo, &yes, 1)
}
func (b *backend) rename(src, dst string, overwrite bool) error {
	parent, e := b.open(filepath.Dir(dst), os.O_RDONLY, 0)
	if e != nil {
		return e
	}
	defer parent.Close()
	f, e := ntOpen(windows.Handle(b.f.Fd()), filepath.FromSlash(src), windows.DELETE|windows.FILE_READ_ATTRIBUTES, windows.FILE_OPEN, 0)
	if e != nil {
		return e
	}
	defer f.Close()
	name, e := windows.UTF16FromString(filepath.Base(dst))
	if e != nil {
		return e
	}
	type info struct {
		Replace uint32
		Root    windows.Handle
		Length  uint32
		Name    [1]uint16
	}
	var base info
	size := int(unsafe.Offsetof(base.Name)) + (len(name)-1)*2
	buf := make([]byte, size)
	p := (*info)(unsafe.Pointer(&buf[0]))
	if overwrite {
		p.Replace = windows.FILE_RENAME_REPLACE_IF_EXISTS
	}
	p.Root = windows.Handle(parent.Fd())
	p.Length = uint32((len(name) - 1) * 2)
	copy(unsafe.Slice(&p.Name[0], len(name)-1), name)
	return windows.NtSetInformationFile(windows.Handle(f.Fd()), &windows.IO_STATUS_BLOCK{}, &buf[0], uint32(size), windows.FileRenameInformation)
}
func setTimes(f *os.File, at, mt time.Time) error {
	a, m := windows.NsecToFiletime(at.UnixNano()), windows.NsecToFiletime(mt.UnixNano())
	return windows.SetFileTime(windows.Handle(f.Fd()), nil, &a, &m)
}
