package activity

import (
	"encoding/json"
	"errors"
	"jetfxp/server/internal/config"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Event struct {
	Sequence   int64     `json:"sequence"`
	Time       time.Time `json:"time"`
	Level      string    `json:"level"`
	EventID    string    `json:"eventId"`
	SessionID  string    `json:"sessionId,omitempty"`
	User       string    `json:"user,omitempty"`
	IP         string    `json:"ip,omitempty"`
	Message    string    `json:"message"`
	Protocol   string    `json:"protocol,omitempty"`
	TransferID string    `json:"transferId,omitempty"`
	FxpRole    string    `json:"fxpRole,omitempty"`
	FxpPeer    string    `json:"fxpPeer,omitempty"`
}
type Session struct {
	ID           string    `json:"id"`
	User         string    `json:"user"`
	UserID       string    `json:"userId"`
	IP           string    `json:"ip"`
	Protocol     string    `json:"protocol"`
	TLS          bool      `json:"tls"`
	Connected    time.Time `json:"connected"`
	LastActivity time.Time `json:"lastActivity"`
	TransferID   string    `json:"transferId"`
	Path         string    `json:"path"`
	Direction    string    `json:"direction"`
	Bytes        int64     `json:"bytes"`
	FxpRole      string    `json:"fxpRole"`
	FxpPeer      string    `json:"fxpPeer"`
	Close        func()    `json:"-"`
	Abort        func()    `json:"-"`
}
type Hub struct {
	mu                   sync.Mutex
	events               []Event
	sessions             map[string]*Session
	seq                  int64
	dir                  string
	logging              config.Logging
	Warning              string
	Uploaded, Downloaded int64
}

func New(dir string) *Hub {
	h := &Hub{sessions: map[string]*Session{}, dir: dir, logging: (config.Logging{}).Effective()}
	if e := os.MkdirAll(dir, 0700); e != nil {
		h.Warning = "Log storage unavailable"
	}
	return h
}
func (h *Hub) Configure(l config.Logging) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.logging = l.Effective()
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		h.Warning = "Log storage unavailable"
		return
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "activity.jsonl.") || entry.IsDir() {
			continue
		}
		number, err := strconv.Atoi(strings.TrimPrefix(entry.Name(), "activity.jsonl."))
		if err == nil && number > h.logging.Archives {
			if err := os.Remove(filepath.Join(h.dir, entry.Name())); err != nil {
				h.Warning = "Log archive cleanup failed"
			}
		}
	}
}
func (h *Hub) Log(level, id, sid, user, ip, message string) {
	h.log(level, id, sid, user, ip, message, "")
}
func (h *Hub) LogTransfer(level, id, sid, user, message, transferID string) {
	h.log(level, id, sid, user, "", message, transferID)
}
func (h *Hub) log(level, id, sid, user, ip, message, transferID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if level == "Debug" && !h.logging.Debug {
		return
	}
	h.seq++
	e := Event{Sequence: h.seq, Time: time.Now().UTC(), Level: level, EventID: id, SessionID: sid, User: user, IP: ip, Message: message}
	if s := h.sessions[sid]; s != nil {
		e.Protocol, e.TransferID, e.FxpRole, e.FxpPeer = s.Protocol, s.TransferID, s.FxpRole, s.FxpPeer
		if e.User == "" {
			e.User = s.User
		}
		if e.IP == "" {
			e.IP = s.IP
		}
	}
	if transferID != "" {
		e.TransferID = transferID
	}
	h.events = append(h.events, e)
	if len(h.events) > 5000 {
		copy(h.events, h.events[len(h.events)-5000:])
		h.events = h.events[:5000]
	}
	p := filepath.Join(h.dir, "activity.jsonl")
	b, _ := json.Marshal(e)
	if st, err := os.Stat(p); err == nil && st.Size()+int64(len(b)+1) > int64(h.logging.MaxMiB)*1024*1024 {
		if err := h.rotate(p); err != nil {
			h.Warning = "Log rotation failed; check disk space and permissions"
			return
		}
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		_, err = f.Write(append(b, '\n'))
		ce := f.Close()
		if err == nil {
			err = ce
		}
	}
	if err != nil {
		h.Warning = "Log storage unavailable; check free space and permissions"
	}
}
func (h *Hub) rotate(p string) error {
	if err := os.Remove(p + "." + strconv.Itoa(h.logging.Archives)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for i := h.logging.Archives - 1; i >= 1; i-- {
		if err := os.Rename(p+"."+strconv.Itoa(i), p+"."+strconv.Itoa(i+1)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Rename(p, p+".1")
}
func (h *Hub) Add(ip, protocol string, tls bool, close func()) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := config.ID()
	h.sessions[id] = &Session{ID: id, IP: ip, Protocol: protocol, TLS: tls, Connected: time.Now().UTC(), LastActivity: time.Now().UTC(), Close: close}
	return id
}
func (h *Hub) Remove(id string) { h.mu.Lock(); delete(h.sessions, id); h.mu.Unlock() }
func (h *Hub) Update(id string, f func(*Session)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.sessions[id]; s != nil {
		f(s)
		s.LastActivity = time.Now().UTC()
	}
}
func (h *Hub) AddBytes(id string, n int64, up bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.sessions[id]; s != nil {
		s.Bytes += n
		s.LastActivity = time.Now().UTC()
	}
	if up {
		h.Uploaded += n
	} else {
		h.Downloaded += n
	}
}
func (h *Hub) Snapshot() ([]Session, []Event, string, int64, int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ss := []Session{}
	for _, s := range h.sessions {
		copy := *s
		copy.Close = nil
		copy.Abort = nil
		ss = append(ss, copy)
	}
	ee := append([]Event{}, h.events...)
	return ss, ee, h.Warning, h.Uploaded, h.Downloaded
}
func (h *Hub) Disconnect(id string, abort bool) bool {
	h.mu.Lock()
	s := h.sessions[id]
	var f func()
	if s != nil {
		if abort {
			f = s.Abort
		} else {
			f = s.Close
		}
	}
	h.mu.Unlock()
	if f != nil {
		f()
		return true
	}
	return false
}
func (h *Hub) CloseAll() {
	h.mu.Lock()
	fs := []func(){}
	for _, s := range h.sessions {
		if s.Close != nil {
			fs = append(fs, s.Close)
		}
	}
	h.mu.Unlock()
	for _, f := range fs {
		f()
	}
}
