package platform

import (
	"errors"
	winio "github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"
)

func sid() (string, error) {
	u, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return "", e
	}
	return u.User.Sid.String(), nil
}

var OperatorSID string

func SetOperator(s string) error {
	if s == "" {
		return nil
	}
	id, e := windows.StringToSid(s)
	if e != nil {
		return e
	}
	_, domain, kind, e := id.LookupAccount("")
	host, _ := os.Hostname()
	if e != nil || !strings.EqualFold(domain, host) || kind != windows.SidTypeUser {
		return errors.New("operator SID must identify a local Windows user")
	}
	OperatorSID = s
	return nil
}
func descriptor() (string, error) {
	s, e := sid()
	if e != nil {
		return "", e
	}
	d := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + s + ")"
	if OperatorSID != "" {
		d += "(A;OICI;FA;;;" + OperatorSID + ")"
	}
	return d, nil
}
func SecureDir(dir string) error {
	d, e := descriptor()
	if e != nil {
		return e
	}
	sd, e := windows.SecurityDescriptorFromString(d)
	if e != nil {
		return e
	}
	acl, _, e := sd.DACL()
	if e != nil {
		return e
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
func Lock(dir string) (func(), error) {
	p, e := windows.UTF16PtrFromString(filepath.Join(dir, "state.lock"))
	if e != nil {
		return nil, e
	}
	h, e := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return nil, errors.New("another engine owns this data directory, or access is denied")
	}
	return func() { windows.CloseHandle(h) }, nil
}
func blob(b []byte) windows.DataBlob {
	if len(b) == 0 {
		return windows.DataBlob{}
	}
	return windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}
func Protect(b []byte) ([]byte, error) {
	in := blob(b)
	var out windows.DataBlob
	flags := uint32(windows.CRYPTPROTECT_UI_FORBIDDEN)
	s, _ := sid()
	if s == "S-1-5-19" || s == "S-1-5-20" || len(s) > 9 && s[:9] == "S-1-5-80-" {
		flags |= windows.CRYPTPROTECT_LOCAL_MACHINE
	}
	if e := windows.CryptProtectData(&in, nil, nil, 0, nil, flags, &out); e != nil {
		return nil, e
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte{}, unsafe.Slice(out.Data, int(out.Size))...), nil
}
func Unprotect(b []byte) ([]byte, error) {
	in := blob(b)
	var out windows.DataBlob
	if e := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); e != nil {
		return nil, e
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte{}, unsafe.Slice(out.Data, int(out.Size))...), nil
}
func ListenIPC(dir, id string) (net.Listener, error) {
	d, e := descriptor()
	if e != nil {
		return nil, e
	}
	return winio.ListenPipe(`\\.\pipe\JetFXP-Server.`+id+`.v1`, &winio.PipeConfig{SecurityDescriptor: d, InputBufferSize: 65536, OutputBufferSize: 65536})
}

// The Windows named-pipe kernel authenticates callers against the restrictive DACL.
// go-winio uses FILE_PIPE_REJECT_REMOTE_CLIENTS and creates the first instance exclusively.
func ValidateIPC(c net.Conn) error {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("cannot inspect local pipe")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	proc := windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")
	result, _, e := proc.Call(f.Fd())
	if result == 0 {
		return e
	}
	defer func() {
		if windows.RevertToSelf() != nil {
			windows.ExitProcess(1)
		}
	}()
	var token windows.Token
	thread, _ := windows.GetCurrentThread()
	if e = windows.OpenThreadToken(thread, windows.TOKEN_QUERY, true, &token); e != nil {
		return e
	}
	defer token.Close()
	user, e := token.GetTokenUser()
	if e != nil {
		return e
	}
	caller := user.User.Sid.String()
	current, e := sid()
	if e != nil {
		return e
	}
	if caller == current || caller == "S-1-5-18" || OperatorSID != "" && caller == OperatorSID {
		return nil
	}
	admin, e := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if e != nil {
		return e
	}
	member, e := token.IsMember(admin)
	if e == nil && member {
		return nil
	}
	return errors.New("local administrator permission required")
}

var _ = os.ErrPermission
