package ipc

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"jetfxp/server/internal/auth"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/platform"
	"jetfxp/server/internal/policy"
	"jetfxp/server/internal/server"
	"net"
	"sync"
	"time"
)

const MaxFrame = 1024 * 1024
const Protocol = 1

type Request struct {
	Version int             `json:"version"`
	ID      string          `json:"id"`
	Method  string          `json:"method"`
	Payload json.RawMessage `json:"payload"`
}
type Failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type Response struct {
	Version int      `json:"version"`
	ID      string   `json:"id"`
	Result  any      `json:"result,omitempty"`
	Error   *Failure `json:"error,omitempty"`
}

func Read(r io.Reader, v any) error {
	var n uint32
	if e := binary.Read(r, binary.LittleEndian, &n); e != nil {
		return e
	}
	if n == 0 || n > MaxFrame {
		return errors.New("invalid IPC frame size")
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(r, b); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}
func Write(w io.Writer, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if len(b) > MaxFrame {
		return errors.New("IPC response too large")
	}
	if e = binary.Write(w, binary.LittleEndian, uint32(len(b))); e != nil {
		return e
	}
	_, e = io.Copy(w, bytes.NewReader(b))
	return e
}
func Serve(l net.Listener, e *server.Engine) {
	slots := make(chan struct{}, 8)
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				defer c.Close()
				c.SetDeadline(time.Now().Add(90 * time.Second))
				var req Request
				if err := Read(c, &req); err != nil {
					return
				}
				if platform.ValidateIPC(c) != nil {
					return
				}
				r := Dispatch(e, req)
				if Write(c, r) == nil && r.Error == nil && req.Method == "Shutdown" && e.Shutdown != nil {
					e.Shutdown()
				}
			}()
		default:
			c.Close()
		}
	}
}

var mutations sync.Mutex

func Decode(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(v)
}
func Dispatch(e *server.Engine, r Request) (resp Response) {
	resp = Response{Version: Protocol, ID: r.ID}
	defer func() {
		if recover() != nil {
			resp.Result = nil
			resp.Error = &Failure{"InternalError", "The engine could not complete this operation"}
		}
	}()
	if r.Version != Protocol || r.ID == "" || len(r.ID) > 128 {
		resp.Error = &Failure{"ProtocolMismatch", "IPC protocol version 1 required"}
		return
	}
	var result any
	var err error
	if e.Store.RecoveryError() != "" && !config.Contains([]string{"Handshake", "GetStatus", "Poll", "ListSessions", "GetRecovery", "RecoverBackup", "Restore", "Shutdown"}, r.Method) {
		resp.Error = &Failure{"RecoveryRequired", "Restore a validated configuration backup before editing or starting listeners"}
		return
	}
	switch r.Method {
	case "Shutdown":
		if e.Shutdown == nil {
			err = errors.New("shutdown is unavailable in offline command mode")
		} else {
			err = e.Stop()
			result = true
		}
	case "GetRecovery":
		candidate, candidateError := e.Store.RecoveryCandidate()
		message := ""
		if candidateError != nil {
			message = candidateError.Error()
		}
		result = map[string]any{"required": e.Store.RecoveryError() != "", "reason": e.Store.RecoveryError(), "backupAvailable": candidateError == nil, "backupError": message, "backup": config.Redact(candidate)}
	case "RecoverBackup":
		mutations.Lock()
		defer mutations.Unlock()
		err = e.RecoverBackup()
		result = e.Status()
	case "TestBindings":
		var p struct {
			Config config.Config `json:"config"`
		}
		err = Decode(r.Payload, &p)
		if err == nil {
			result, err = e.TestBindings(p.Config)
		}
	case "Handshake":
		result = map[string]any{"protocolVersion": Protocol, "instanceId": e.Store.Get().InstanceID, "pid": e.Status().PID, "version": e.Status().Version}
	case "GetStatus":
		result = e.Status()
	case "GetConfig":
		result = config.Redact(e.Store.Get())
	case "ListSessions":
		result = e.Status().Sessions
	case "Poll":
		var q struct {
			After int64 `json:"after"`
		}
		err = Decode(r.Payload, &q)
		if err == nil {
			_, events, warning, _, _ := e.Hub.Snapshot()
			out := events[:0]
			for _, v := range events {
				if v.Sequence > q.After {
					out = append(out, v)
				}
			}
			if len(out) > 500 {
				out = out[len(out)-500:]
			}
			result = map[string]any{"events": out, "warning": warning}
		}
	case "Start":
		err = e.Start()
		result = e.Status()
	case "Stop":
		err = e.Stop()
		result = e.Status()
	case "Restart":
		err = e.Restart()
		result = e.Status()
	case "DisconnectSession", "AbortTransfer":
		var p struct {
			SessionID string `json:"sessionId"`
		}
		err = Decode(r.Payload, &p)
		if err == nil && !e.Hub.Disconnect(p.SessionID, r.Method == "AbortTransfer") {
			err = errors.New("session or transfer no longer exists")
		}
		result = true
	case "ValidateConfig", "ApplyConfig":
		mutations.Lock()
		defer mutations.Unlock()
		var p struct {
			Config           config.Config     `json:"config"`
			ExpectedRevision int64             `json:"expectedRevision"`
			Restart          bool              `json:"restart"`
			Passwords        map[string]string `json:"passwords"`
		}
		err = Decode(r.Payload, &p)
		if err == nil {
			for i := range p.Config.Users {
				if pass, ok := p.Passwords[p.Config.Users[i].ID]; ok {
					p.Config.Users[i].PasswordHash, err = auth.Hash(pass)
					if err != nil {
						break
					}
				}
				if p.Config.Users[i].PasswordHash == config.Redacted {
					for _, u := range e.Store.Get().Users {
						if u.ID == p.Config.Users[i].ID {
							p.Config.Users[i].PasswordHash = u.PasswordHash
						}
					}
				}
			}
		}
		if err == nil {
			if r.Method == "ValidateConfig" {
				err = e.Validate(p.Config)
				result = map[string]any{"valid": err == nil, "requiresRestart": e.RequiresRestart(p.Config)}
			} else {
				err = e.Apply(p.Config, p.ExpectedRevision, p.Restart)
				result = config.Redact(e.Store.Get())
			}
		}
	case "ResetPassword":
		mutations.Lock()
		defer mutations.Unlock()
		var p struct {
			UserID           string `json:"userId"`
			Password         string `json:"password"`
			ExpectedRevision int64  `json:"expectedRevision"`
		}
		err = Decode(r.Payload, &p)
		if err == nil {
			c := e.Store.Get()
			var hash string
			hash, err = auth.Hash(p.Password)
			found := false
			if err == nil {
				for i := range c.Users {
					if c.Users[i].ID == p.UserID && !c.Users[i].Guest {
						c.Users[i].PasswordHash = hash
						found = true
					}
				}
				if !found {
					err = errors.New("account not found")
				} else {
					err = e.Store.Apply(c, p.ExpectedRevision)
					if err == nil {
						for _, s := range e.Status().Sessions {
							if s.UserID == p.UserID {
								e.Hub.Disconnect(s.ID, false)
							}
						}
					}
				}
			}
		}
		result = true
	case "GenerateIdentity":
		mutations.Lock()
		defer mutations.Unlock()
		var p struct {
			Kind  string   `json:"kind"`
			Names []string `json:"names"`
		}
		err = Decode(r.Payload, &p)
		if err == nil {
			result, err = e.Keys.Generate(p.Kind, p.Names)
		}
	case "ImportIdentity":
		mutations.Lock()
		defer mutations.Unlock()
		var p struct {
			Kind        string `json:"kind"`
			Private     string `json:"private"`
			Certificate string `json:"certificate"`
		}
		err = Decode(r.Payload, &p)
		if err == nil {
			result, err = e.Keys.Import(p.Kind, p.Private, p.Certificate)
		}
	case "GetIdentity":
		var p struct {
			ID string `json:"id"`
		}
		err = Decode(r.Payload, &p)
		if err == nil {
			result, err = e.Keys.Info(p.ID)
		}
	case "EffectiveRights":
		var p struct {
			UserID string `json:"userId"`
			Path   string `json:"path"`
		}
		err = Decode(r.Payload, &p)
		if err == nil {
			v, pe := policy.Path("/", p.Path)
			err = pe
			if err == nil {
				c := e.Store.Get()
				rights := map[string]any{}
				found := false
				for _, u := range c.Users {
					if u.ID == p.UserID {
						found = true
						for _, r := range config.Rights {
							ok, origin := policy.Effective(c, u, v, r)
							rights[r] = map[string]any{"allowed": ok, "source": origin}
						}
					}
				}
				if !found {
					err = errors.New("account not found")
				}
				result = rights
			}
		}
	case "Backup":
		raw, er := json.Marshal(e.Store.Get())
		if er == nil {
			raw, er = platform.Protect(raw)
		}
		result = raw
		err = er
	case "Restore":
		mutations.Lock()
		defer mutations.Unlock()
		var p struct {
			Data             []byte `json:"data"`
			ExpectedRevision int64  `json:"expectedRevision"`
		}
		err = Decode(r.Payload, &p)
		if err == nil && e.Status().State == "Running" {
			err = errors.New("stop the server before restoring")
		}
		if err == nil {
			var raw []byte
			raw, err = platform.Unprotect(p.Data)
			if err == nil {
				var c config.Config
				err = json.Unmarshal(raw, &c)
				if err == nil {
					c.InstanceID = e.Store.Get().InstanceID
					c.AutoStart = false
					if e.Store.RecoveryError() != "" {
						err = e.RecoverConfiguration(c)
					} else {
						err = e.Apply(c, p.ExpectedRevision, false)
					}
					result = config.Redact(e.Store.Get())
				}
			}
		}
	default:
		err = fmt.Errorf("unknown method %q", r.Method)
	}
	if err != nil {
		resp.Error = &Failure{Code: "OperationFailed", Message: err.Error()}
	} else {
		resp.Result = result
	}
	return
}
