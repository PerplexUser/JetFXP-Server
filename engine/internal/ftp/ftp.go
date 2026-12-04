package ftp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	lib "github.com/fclairamb/ftpserverlib"
	"io"
	"jetfxp/server/internal/activity"
	"jetfxp/server/internal/auth"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/fxp"
	"jetfxp/server/internal/limits"
	"jetfxp/server/internal/policy"
	"jetfxp/server/internal/storage"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"
)

type Driver struct {
	Config     func() config.Config
	Listener   net.Listener
	Definition config.Listener
	TLS        *tls.Config
	Auth       *auth.Auth
	Storage    *storage.Manager
	Limits     *limits.Manager
	Hub        *activity.Hub
	mu         sync.Mutex
	tickets    map[string]*tls.Config
}
type session struct {
	id                   string
	user                 config.User
	fs                   *storage.FS
	cancel               context.CancelFunc
	release, releaseUser func()
	ctx                  context.Context
	pbsz                 bool
}

func (d *Driver) GetSettings() (*lib.Settings, error) {
	c := d.Config()
	mode := lib.ClearOrEncrypted
	if d.Definition.TLSMode == "Required" {
		mode = lib.MandatoryEncryption
	}
	if d.Definition.Type == "FtpsImplicit" {
		mode = lib.ImplicitEncryption
	}
	return &lib.Settings{Listener: d.Listener, TLSRequired: mode, Banner: "JetFXP-Server", PassiveTransferPortRange: &lib.PortRange{Start: c.PassiveRange.First, End: c.PassiveRange.Last}, IdleTimeout: c.Limits.IdleSeconds, ConnectionTimeout: 30, TransferIdleTimeout: c.Limits.TransferSeconds, ActiveTransferPortNon20: true, DisableSite: true, DisableLISTArgs: true, EnableHASH: true, DefaultTransferType: lib.TransferTypeBinary, PublicIPResolver: func(cc lib.ClientContext) (string, error) {
		ip, _, _ := net.SplitHostPort(cc.RemoteAddr().String())
		a, _ := netip.ParseAddr(ip)
		local, _, _ := net.SplitHostPort(cc.LocalAddr().String())
		if c.PublicIPv4 == "" {
			return local, nil
		}
		for _, cidr := range c.LANCIDRs {
			p, e := netip.ParsePrefix(cidr)
			if e == nil && p.Contains(a.Unmap()) {
				return local, nil
			}
		}
		return c.PublicIPv4, nil
	}, ActiveTransferLocalIPResolver: func(cc lib.ClientContext) net.IP {
		a, _, _ := net.SplitHostPort(cc.LocalAddr().String())
		return net.ParseIP(a)
	}}, nil
}
func (d *Driver) GetTLSConfig() (*tls.Config, error) {
	if d.TLS == nil || d.Definition.TLSMode == "Off" && d.Definition.Type != "FtpsImplicit" {
		return nil, errors.New("TLS disabled")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.tickets == nil {
		d.tickets = map[string]*tls.Config{}
	}
	base := d.TLS.Clone()
	base.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		cfg := d.TLS.Clone()
		var key [32]byte
		if _, e := rand.Read(key[:]); e != nil {
			return nil, e
		}
		cfg.SetSessionTicketKeys([][32]byte{key})
		d.mu.Lock()
		d.tickets[hello.Conn.RemoteAddr().String()] = cfg
		d.mu.Unlock()
		return cfg, nil
	}
	return base, nil
}
func (d *Driver) SessionTLS(cc lib.ClientContext) (*tls.Config, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	cfg := d.tickets[cc.RemoteAddr().String()]
	if cfg == nil {
		return nil, errors.New("TLS control session missing")
	}
	copy := cfg.Clone()
	copy.VerifyConnection = func(state tls.ConnectionState) error {
		if !state.DidResume {
			if s, ok := cc.Extra().(*session); ok {
				d.Hub.Log("Warning", "DataTLSRejected", s.id, s.user.Login, "", "FTPS data connection did not resume its control TLS session")
			}
			return errors.New("data TLS must resume its control session")
		}
		return nil
	}
	return copy, nil
}
func (d *Driver) ClientConnected(cc lib.ClientContext) (string, error) {
	c := d.Config()
	ip, _, e := net.SplitHostPort(cc.RemoteAddr().String())
	if e != nil {
		return "Rejected", e
	}
	a, _ := netip.ParseAddr(ip)
	if !policy.IPAllowed(a, c.Security.IPAccess) {
		return "Rejected", os.ErrPermission
	}
	release, e := d.Limits.Session(a.Unmap().String(), c.Limits)
	if e != nil {
		return "Session limit reached", e
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{release: release, cancel: cancel, ctx: ctx}
	s.id = d.Hub.Add(a.Unmap().String(), "FTP", cc.HasTLSForControl(), func() { cancel(); cc.Close() })
	cc.SetExtra(s)
	d.Hub.Update(s.id, func(s *activity.Session) { s.Abort = func() { cc.AbortTransfer() } })
	d.Hub.Log("Info", "Connected", s.id, "", ip, "FTP connection accepted")
	return "JetFXP-Server ready", nil
}
func (d *Driver) ClientDisconnected(cc lib.ClientContext) {
	if s, ok := cc.Extra().(*session); ok {
		s.cancel()
		if s.fs != nil {
			s.fs.Close()
		}
		if s.releaseUser != nil {
			s.releaseUser()
		}
		s.release()
		d.Hub.Remove(s.id)
		d.Hub.Log("Info", "Disconnected", s.id, s.user.Login, "", "FTP session closed")
	}
	d.mu.Lock()
	delete(d.tickets, cc.RemoteAddr().String())
	d.mu.Unlock()
}
func (d *Driver) AuthUser(cc lib.ClientContext, login, password string) (lib.ClientDriver, error) {
	s, ok := cc.Extra().(*session)
	if !ok {
		return nil, auth.ErrLogin
	}
	if s.fs != nil {
		return nil, errors.New("reconnect to change account")
	}
	host, _, _ := net.SplitHostPort(cc.RemoteAddr().String())
	ip, _ := netip.ParseAddr(host)
	protocol := "Ftp"
	if cc.HasTLSForControl() {
		protocol = "Ftps"
	}
	c := d.Config()
	u, e := d.Auth.Authenticate(c, login, password, nil, ip, protocol)
	if e != nil {
		d.Hub.Log("Warning", "AuthFailed", s.id, "", host, "FTP authentication failed")
		return nil, e
	}
	max := c.Limits.PerUser
	if u.MaxSessions > 0 && u.MaxSessions < max {
		max = u.MaxSessions
	}
	release, e := d.Limits.User(u.ID, max)
	if e != nil {
		return nil, e
	}
	fs, e := storage.New(c, u, d.Storage, s.id, s.ctx)
	if e != nil {
		release()
		return nil, e
	}
	s.fs = fs
	s.user = u
	s.releaseUser = release
	d.Hub.Update(s.id, func(s *activity.Session) {
		s.User = u.Login
		s.UserID = u.ID
		s.Protocol = protocol
		s.TLS = cc.HasTLSForControl()
	})
	d.Hub.Log("Info", "Authenticated", s.id, u.Login, host, protocol+" authentication succeeded")
	return &driverFS{fs}, nil
}
func (d *Driver) CheckCommand(cc lib.ClientContext, cmd, arg string) *lib.AnswerCommand {
	deny := func(code int, msg string) *lib.AnswerCommand { return &lib.AnswerCommand{Code: code, Message: msg} }
	s, _ := cc.Extra().(*session)
	if len(arg) > 8192 || strings.ContainsAny(arg, "\x00\r\n") {
		return deny(501, "Invalid command")
	}
	if s != nil {
		d.Hub.Update(s.id, func(s *activity.Session) {})
	}
	switch cmd {
	case "AUTH":
		if d.Definition.TLSMode == "Off" && d.Definition.Type != "FtpsImplicit" {
			return deny(502, "TLS disabled")
		}
	case "USER":
		if s != nil && s.fs != nil {
			return deny(503, "Reconnect to change account")
		}
	case "PASS":
		if d.Definition.TLSMode == "Required" && !cc.HasTLSForControl() {
			return deny(530, "AUTH TLS required")
		}
	case "PBSZ":
		if !cc.HasTLSForControl() || arg != "0" {
			return deny(503, "TLS and PBSZ 0 required")
		}
		if s != nil {
			s.pbsz = true
		}
	case "PROT":
		if !cc.HasTLSForControl() || s == nil || !s.pbsz {
			return deny(503, "PBSZ 0 required")
		}
		if strings.ToUpper(arg) != "P" {
			return deny(534, "Only PROT P is permitted")
		}
	case "CCC":
		return deny(502, "CCC is not supported")
	case "REIN":
		return deny(502, "Reconnect to reset session")
	case "PASV", "EPSV", "PORT", "EPRT", "LIST", "MLSD", "NLST", "RETR", "STOR", "APPE":
		if cc.HasTLSForControl() && (s == nil || !s.pbsz || !cc.HasTLSForTransfers()) {
			return deny(503, "PBSZ 0 and PROT P required")
		}
	}
	paths := []string{"CWD", "RETR", "STOR", "APPE", "SIZE", "MDTM", "RNFR", "RNTO", "DELE", "MKD", "RMD", "LIST", "MLSD", "MLST", "NLST", "STAT", "HASH", "XSHA256"}
	if config.Contains(paths, cmd) && arg != "" {
		if _, e := policy.Path(cc.Path(), arg); e != nil {
			return deny(550, "Invalid virtual path")
		}
	}
	if cmd == "MFMT" {
		bits := strings.SplitN(arg, " ", 2)
		if len(bits) != 2 {
			return deny(501, "Timestamp and path required")
		}
		if _, e := policy.Path(cc.Path(), bits[1]); e != nil {
			return deny(550, "Invalid virtual path")
		}
	}
	return nil
}
func (d *Driver) CheckDataAddress(cc lib.ClientContext, addr *net.TCPAddr, channel lib.DataChannel) error {
	s, ok := cc.Extra().(*session)
	if !ok || s.fs == nil {
		return os.ErrPermission
	}
	host, _, _ := net.SplitHostPort(cc.RemoteAddr().String())
	control, e := netip.ParseAddr(host)
	if e != nil {
		return e
	}
	peer, ok := netip.AddrFromSlice(addr.IP)
	if !ok {
		return os.ErrPermission
	}
	active := channel == lib.DataChannelActive
	if active && peer.Unmap().Is4() != control.Unmap().Is4() {
		return os.ErrPermission
	}
	c := d.Config()
	e = fxp.Allowed(c, s.user, control, peer, addr.Port, active, cc.HasTLSForControl(), fxp.OwnIPs())
	if e == nil && peer.Unmap() != control.Unmap() {
		role := "Target"
		if active {
			role = "Source"
		}
		d.Hub.Update(s.id, func(s *activity.Session) { s.FxpRole = role; s.FxpPeer = peer.String() })
		d.Hub.Log("Info", "FxpPeerAccepted", s.id, s.user.Login, peer.String(), "Direct FXP "+role)
	}
	return e
}

type driverFS struct{ *storage.FS }

func (f *driverFS) OpenDirectory(name string) (lib.DirectoryStream, error) {
	return f.FS.Directory(name)
}

func (f *driverFS) GetHandle(name string, flags int, offset int64) (lib.FileTransfer, error) {
	h, e := f.Transfer(name, flags, offset)
	if e != nil {
		return nil, mapError(e)
	}
	return &transferFile{h}, nil
}

type transferFile struct{ *storage.File }

func mapError(e error) error {
	if errors.Is(e, storage.ErrQuota) || errors.Is(e, storage.ErrDiskFull) {
		return lib.ErrStorageExceeded
	}
	return e
}
func (f *transferFile) Write(p []byte) (int, error) { n, e := f.File.Write(p); return n, mapError(e) }
func (f *transferFile) Close() error                { return mapError(f.File.Close()) }
func (f *driverFS) ComputeHash(name string, algo lib.HASHAlgo, start, end int64) (string, error) {
	if algo != lib.HASHAlgoSHA256 {
		return "", errors.New("only SHA-256 supported")
	}
	h, e := f.Transfer(name, os.O_RDONLY, start)
	if e != nil {
		return "", e
	}
	defer h.Close()
	sum := sha256.New()
	var r io.Reader = h
	if end >= start && end > 0 {
		r = io.LimitReader(h, end-start+1)
	}
	_, e = io.CopyBuffer(sum, r, make([]byte, 128*1024))
	if e != nil {
		h.TransferError(e)
		return "", e
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

var _ = time.Second
