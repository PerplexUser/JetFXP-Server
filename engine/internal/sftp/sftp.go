package sftp

import (
	"context"
	"errors"
	lib "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"io"
	"jetfxp/server/internal/activity"
	"jetfxp/server/internal/auth"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/limits"
	"jetfxp/server/internal/policy"
	"jetfxp/server/internal/storage"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"
)

type Server struct {
	Config  func() config.Config
	Auth    *auth.Auth
	Storage *storage.Manager
	Limits  *limits.Manager
	Hub     *activity.Hub
	Key     ssh.Signer
}

func (s *Server) Serve(l net.Listener) {
	for {
		conn, e := l.Accept()
		if e != nil {
			return
		}
		go s.serve(conn)
	}
}

type progressConn struct {
	net.Conn
	idle      time.Duration
	mu        sync.Mutex
	handshake bool
}

func (p *progressConn) Read(b []byte) (int, error) {
	p.mu.Lock()
	if !p.handshake {
		p.Conn.SetReadDeadline(time.Now().Add(p.idle))
	}
	p.mu.Unlock()
	return p.Conn.Read(b)
}
func (p *progressConn) Write(b []byte) (int, error) {
	p.mu.Lock()
	if !p.handshake {
		p.Conn.SetWriteDeadline(time.Now().Add(p.idle))
	}
	p.mu.Unlock()
	return p.Conn.Write(b)
}
func (s *Server) serve(raw net.Conn) {
	defer raw.Close()
	c := s.Config()
	host, _, e := net.SplitHostPort(raw.RemoteAddr().String())
	if e != nil {
		return
	}
	ip, e := netip.ParseAddr(host)
	if e != nil || !policy.IPAllowed(ip, c.Security.IPAccess) {
		return
	}
	release, e := s.Limits.Session(ip.Unmap().String(), c.Limits)
	if e != nil {
		return
	}
	defer release()
	raw.SetDeadline(time.Now().Add(30 * time.Second))
	conn := &progressConn{Conn: raw, idle: time.Duration(c.Limits.IdleSeconds) * time.Second, handshake: true}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	id := s.Hub.Add(ip.String(), "Sftp", true, func() { cancel(); raw.Close() })
	defer s.Hub.Remove(id)
	var user config.User
	var userRelease func()
	defer func() {
		if userRelease != nil {
			userRelease()
		}
	}()
	authenticate := func(meta ssh.ConnMetadata, password string, key ssh.PublicKey) (*ssh.Permissions, error) {
		u, e := s.Auth.Authenticate(s.Config(), meta.User(), password, key, ip, "Sftp")
		if e != nil {
			s.Hub.Log("Warning", "AuthFailed", id, "", host, "SFTP authentication failed")
			return nil, e
		}
		max := c.Limits.PerUser
		if u.MaxSessions > 0 && u.MaxSessions < max {
			max = u.MaxSessions
		}
		r, e := s.Limits.User(u.ID, max)
		if e != nil {
			return nil, e
		}
		if userRelease != nil {
			userRelease()
		}
		userRelease = r
		user = u
		return &ssh.Permissions{}, nil
	}
	alg := ssh.SupportedAlgorithms()
	sshConfig := &ssh.ServerConfig{Config: ssh.Config{KeyExchanges: alg.KeyExchanges, Ciphers: alg.Ciphers, MACs: alg.MACs}, MaxAuthTries: 5, ServerVersion: "SSH-2.0-JetFXP-Server", PasswordCallback: func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) { return authenticate(m, string(p), nil) }, PublicKeyCallback: func(m ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) { return authenticate(m, "", k) }, PublicKeyAuthAlgorithms: alg.PublicKeyAuths}
	sshConfig.AddHostKey(s.Key)
	sshConn, channels, requests, e := ssh.NewServerConn(conn, sshConfig)
	if e != nil {
		return
	}
	defer sshConn.Close()
	conn.mu.Lock()
	conn.handshake = false
	conn.mu.Unlock()
	raw.SetDeadline(time.Now().Add(conn.idle))
	go ssh.DiscardRequests(requests)
	s.Hub.Update(id, func(x *activity.Session) { x.User = user.Login; x.UserID = user.ID })
	s.Hub.Log("Info", "Authenticated", id, user.Login, host, "SFTP authentication succeeded")
	fs, e := storage.New(c, user, s.Storage, id, ctx)
	if e != nil {
		return
	}
	defer fs.Close()
	var wg sync.WaitGroup
	used := false
	for ch := range channels {
		if ch.ChannelType() != "session" || used {
			ch.Reject(ssh.Prohibited, "Only one SFTP subsystem channel per session")
			continue
		}
		used = true
		channel, reqs, e := ch.Accept()
		if e != nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer channel.Close()
			started := false
			for req := range reqs {
				if req.Type != "subsystem" || started {
					req.Reply(false, nil)
					continue
				}
				var payload struct{ Name string }
				if e := ssh.Unmarshal(req.Payload, &payload); e != nil || payload.Name != "sftp" {
					req.Reply(false, nil)
					continue
				}
				started = true
				req.Reply(true, nil)
				handler := &handlers{fs}
				rs := lib.NewRequestServer(channel, lib.Handlers{FileGet: handler, FilePut: handler, FileCmd: handler, FileList: handler}, lib.WithRSMaxTxPacket(128*1024))
				s.Hub.Update(id, func(x *activity.Session) { x.Abort = func() { rs.Close() } })
				go func() {
					for r := range reqs {
						r.Reply(false, nil)
					}
				}()
				serveErr := rs.Serve()
				rs.Close()
				if serveErr != nil && serveErr != io.EOF {
					s.Hub.Log("Warning", "SessionEnded", id, user.Login, host, "SFTP session interrupted")
				}
				return
			}
		}()
	}
	cancel()
	wg.Wait()
}

type handlers struct{ fs *storage.FS }

func (h *handlers) Fileread(r *lib.Request) (io.ReaderAt, error) {
	return h.fs.Transfer(r.Filepath, os.O_RDONLY, 0)
}
func (h *handlers) Filewrite(r *lib.Request) (io.WriterAt, error)         { return h.open(r) }
func (h *handlers) OpenFile(r *lib.Request) (lib.WriterAtReaderAt, error) { return h.open(r) }
func (h *handlers) open(r *lib.Request) (*storage.File, error) {
	p := r.Pflags()
	flags := os.O_WRONLY
	if p.Read {
		flags = os.O_RDWR
	}
	if p.Creat {
		flags |= os.O_CREATE
	}
	if p.Excl {
		flags |= os.O_EXCL
	}
	if p.Trunc {
		flags |= os.O_TRUNC
	}
	if p.Append {
		flags |= os.O_APPEND
	}
	return h.fs.Transfer(r.Filepath, flags, 0)
}
func (h *handlers) Filecmd(r *lib.Request) error {
	switch r.Method {
	case "Rename":
		return h.fs.Move(r.Filepath, r.Target, false)
	case "Rmdir":
		return h.fs.RemoveDir(r.Filepath)
	case "Mkdir":
		return h.fs.Mkdir(r.Filepath, 0750)
	case "Remove":
		return h.fs.Remove(r.Filepath)
	case "Setstat":
		f := r.AttrFlags()
		a := r.Attributes()
		if f.Size || f.UidGid || f.Permissions || r.Flags&0x80000000 != 0 {
			return lib.ErrSSHFxOpUnsupported
		}
		if f.Acmodtime {
			return h.fs.Chtimes(r.Filepath, time.Unix(int64(a.Atime), 0), time.Unix(int64(a.Mtime), 0))
		}
		return nil
	default:
		return lib.ErrSSHFxOpUnsupported
	}
}
func (h *handlers) PosixRename(r *lib.Request) error { return h.fs.Move(r.Filepath, r.Target, true) }
func (h *handlers) Filelist(r *lib.Request) (lib.ListerAt, error) {
	switch r.Method {
	case "List":
		return h.fs.Directory(r.Filepath)
	case "Stat", "Lstat":
		x, e := h.fs.Stat(r.Filepath)
		if e != nil {
			return nil, e
		}
		return infos{x}, nil
	default:
		return nil, lib.ErrSSHFxOpUnsupported
	}
}
func (h *handlers) Lstat(r *lib.Request) (lib.ListerAt, error) { return h.Filelist(r) }
func (h *handlers) RealPath(p string) (string, error) {
	v, e := policy.Path("/", p)
	if e != nil {
		return "", e
	}
	if e = policy.Check(h.fs.C, h.fs.U, v, "traverse"); e != nil {
		return "", e
	}
	return v, nil
}
func (h *handlers) Readlink(p string) (string, error) { return "", lib.ErrSSHFxOpUnsupported }

type infos []os.FileInfo

func (xs infos) ListAt(dst []os.FileInfo, off int64) (int, error) {
	if off < 0 {
		return 0, os.ErrInvalid
	}
	if off >= int64(len(xs)) {
		return 0, io.EOF
	}
	n := copy(dst, xs[off:])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}
func Init() error { return lib.SetSFTPExtensions("posix-rename@openssh.com") }

var _ = errors.New
