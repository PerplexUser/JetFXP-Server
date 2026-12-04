package server

import (
	"crypto/tls"
	"errors"
	"fmt"
	ftpLib "github.com/fclairamb/ftpserverlib"
	"jetfxp/server/internal/activity"
	"jetfxp/server/internal/auth"
	"jetfxp/server/internal/config"
	ftpServer "jetfxp/server/internal/ftp"
	"jetfxp/server/internal/identity"
	"jetfxp/server/internal/limits"
	sftpServer "jetfxp/server/internal/sftp"
	"jetfxp/server/internal/storage"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"time"
)

type Engine struct {
	Shutdown  func()
	mu        sync.Mutex
	view      atomic.Value
	Store     *config.Store
	Keys      identity.Store
	Auth      *auth.Auth
	Limits    *limits.Manager
	Hub       *activity.Hub
	Storage   *storage.Manager
	state     string
	lastError string
	started   time.Time
	listeners []net.Listener
	stoppers  []func()
	addresses []string
}
type Status struct {
	State      string             `json:"state"`
	Error      string             `json:"error,omitempty"`
	Started    time.Time          `json:"started"`
	Listeners  []string           `json:"listeners"`
	Version    string             `json:"version"`
	PID        int                `json:"pid"`
	Sessions   []activity.Session `json:"sessions"`
	LogWarning string             `json:"logWarning"`
	Uploaded   int64              `json:"uploaded"`
	Downloaded int64              `json:"downloaded"`
}

func New(store *config.Store) *Engine {
	h := activity.New(filepath.Join(store.Dir, "logs"))
	h.Configure(store.Get().Logging)
	l := limits.New()
	e := &Engine{Store: store, Keys: identity.Store{Dir: filepath.Join(store.Dir, "keys")}, Auth: auth.New(), Limits: l, Hub: h, Storage: storage.NewManager(l, h), state: "Stopped"}
	if err := store.RecoveryError(); err != "" {
		e.state, e.lastError = "RecoveryRequired", err
	}
	e.publishState()
	return e
}

// Lifecycle writes occur under mu; UI polling never waits through stop grace.
func (e *Engine) publishState() {
	e.view.Store(Status{State: e.state, Error: e.lastError, Started: e.started, Listeners: append([]string{}, e.addresses...), Version: "1.0.0", PID: os.Getpid()})
}
func (e *Engine) Status() Status {
	s := e.view.Load().(Status)
	s.Listeners = append([]string{}, s.Listeners...)
	s.Sessions, _, s.LogWarning, s.Uploaded, s.Downloaded = e.Hub.Snapshot()
	return s
}
func (e *Engine) Validate(c config.Config) error {
	if err := config.Validate(c); err != nil {
		return err
	}
	if err := auth.ValidateKeys(c); err != nil {
		return err
	}
	exe, _ := os.Executable()
	if err := storage.ValidateRoots(c, e.Store.Dir, filepath.Dir(exe)); err != nil {
		return err
	}
	for _, l := range c.Listeners {
		if !l.Enabled {
			continue
		}
		if l.Type == "Sftp" {
			if _, err := e.Keys.SSH(c.SSHIdentity); err != nil {
				return err
			}
		} else if l.Type == "FtpsImplicit" || l.TLSMode != "Off" {
			if _, err := e.Keys.TLS(c.TLSIdentity); err != nil {
				return err
			}
		}
	}
	return nil
}
func (e *Engine) Start() error { e.mu.Lock(); defer e.mu.Unlock(); return e.startLocked() }
func (e *Engine) startLocked() error {
	if e.Store.RecoveryError() != "" {
		return errors.New("restore a validated configuration before starting listeners")
	}
	if e.state == "Running" {
		return nil
	}
	e.state = "Starting"
	e.lastError = ""
	e.publishState()
	c := e.Store.Get()
	fail := func(err error) error {
		for _, l := range e.listeners {
			l.Close()
		}
		e.listeners = nil
		e.stoppers = nil
		e.addresses = nil
		e.state = "Error"
		e.lastError = err.Error()
		e.publishState()
		e.Hub.Log("Error", "StartFailed", "", "", "", err.Error())
		return err
	}
	if !c.SetupCompleted {
		return fail(errors.New("complete setup before starting listeners"))
	}
	if err := e.Validate(c); err != nil {
		return fail(err)
	}
	var starters []func()
	for _, def := range c.Listeners {
		if !def.Enabled {
			continue
		}
		for _, addr := range def.Bind {
			ip, _ := netip.ParseAddr(addr)
			network := "tcp6"
			if ip.Is4() {
				network = "tcp4"
			}
			binding := net.JoinHostPort(addr, fmt.Sprint(def.Port))
			l, err := net.Listen(network, binding)
			if err != nil {
				return fail(fmt.Errorf("%s listener %s: cannot bind; check the address, port and other services", def.Type, binding))
			}
			e.listeners = append(e.listeners, l)
			e.addresses = append(e.addresses, def.Type+" "+binding)
			if def.Type == "Sftp" {
				key, _ := e.Keys.SSH(c.SSHIdentity)
				s := &sftpServer.Server{Config: e.Store.Get, Auth: e.Auth, Storage: e.Storage, Limits: e.Limits, Hub: e.Hub, Key: key}
				starters = append(starters, func() { go s.Serve(l) })
			} else {
				var cfg *tls.Config
				if def.TLSMode != "Off" || def.Type == "FtpsImplicit" {
					cfg, _ = e.Keys.TLS(c.TLSIdentity)
				}
				d := &ftpServer.Driver{Config: e.Store.Get, Listener: l, Definition: def, TLS: cfg, Auth: e.Auth, Storage: e.Storage, Limits: e.Limits, Hub: e.Hub}
				if def.Type == "FtpsImplicit" {
					tc, err := d.GetTLSConfig()
					if err != nil {
						return fail(err)
					}
					d.Listener = tls.NewListener(l, tc)
				}
				s := ftpLib.NewFtpServer(d)
				if err = s.Listen(); err != nil {
					return fail(err)
				}
				e.stoppers = append(e.stoppers, func() { s.Stop() })
				starters = append(starters, func() { go s.Serve() })
			}
		}
	}
	if len(starters) == 0 {
		return fail(errors.New("enable at least one listener"))
	}
	e.state = "Running"
	e.started = time.Now().UTC()
	e.publishState()
	for _, f := range starters {
		f()
	}
	e.Hub.Log("Info", "Started", "", "", "", "All configured listeners are running")
	return nil
}
func (e *Engine) Stop() error { e.mu.Lock(); defer e.mu.Unlock(); return e.stopLocked() }
func (e *Engine) stopLocked() error {
	if e.state == "RecoveryRequired" {
		return nil
	}
	if e.state == "Stopped" {
		return nil
	}
	e.state = "Stopping"
	e.publishState()
	for _, l := range e.listeners {
		l.Close()
	}
	deadline := time.Now().Add(time.Duration(e.Store.Get().Limits.StopSeconds) * time.Second)
	for e.Limits.ActiveTransfers() > 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	e.Hub.CloseAll()
	for _, f := range e.stoppers {
		f()
	}
	e.listeners = nil
	e.stoppers = nil
	e.addresses = nil
	e.state = "Stopped"
	e.publishState()
	e.Hub.Log("Info", "Stopped", "", "", "", "Listeners and sessions stopped")
	return nil
}
func (e *Engine) Restart() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopLocked()
	return e.startLocked()
}
func (e *Engine) Apply(c config.Config, revision int64, restart bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	old := e.Store.Get()
	if old.Revision != revision {
		return errors.New("revision conflict; reload configuration")
	}
	for i := range c.Users {
		if c.Users[i].PasswordHash == config.Redacted {
			for _, u := range old.Users {
				if u.ID == c.Users[i].ID {
					c.Users[i].PasswordHash = u.PasswordHash
				}
			}
		}
	}
	if err := e.Validate(c); err != nil {
		return err
	}
	running := e.state == "Running"
	if running && !requiresRestart(old, c) {
		if err := e.Store.Apply(c, revision); err != nil {
			return err
		}
		e.Hub.Configure(c.Logging)
		sessions, _, _, _, _ := e.Hub.Snapshot()
		for _, session := range sessions {
			var a, b config.User
			for _, u := range old.Users {
				if u.ID == session.UserID {
					a = u
				}
			}
			for _, u := range c.Users {
				if u.ID == session.UserID {
					b = u
				}
			}
			if old.Mode != c.Mode || !reflect.DeepEqual(a, b) || !reflect.DeepEqual(old.Groups, c.Groups) {
				e.Hub.Disconnect(session.ID, false)
			}
		}
		return nil
	}
	if running && !restart {
		return errors.New("saving running configuration requires confirmed listener restart")
	}
	if running {
		e.stopLocked()
	}
	if err := e.Store.Apply(c, revision); err != nil {
		if running {
			_ = e.startLocked()
		}
		return err
	}
	e.Hub.Configure(c.Logging)
	if running {
		if err := e.startLocked(); err != nil {
			restore := old
			restore.Revision = e.Store.Get().Revision
			if re := e.Store.Apply(restore, restore.Revision); re != nil {
				return fmt.Errorf("new configuration failed; rollback failed: %w", re)
			}
			if re := e.startLocked(); re != nil {
				return fmt.Errorf("new configuration failed; previous configuration remains stopped: %w", re)
			}
			return errors.New("new configuration could not start; previous configuration restored")
		}
	}
	return nil
}
