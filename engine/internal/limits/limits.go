package limits

import (
	"errors"
	"jetfxp/server/internal/config"
	"os"
	"strings"
	"sync"
)

var ErrLimit = errors.New("resource limit reached")

type Manager struct {
	mu                  sync.Mutex
	ips, users          map[string]int
	sessions, transfers int
	writers             map[string]bool
	global              bucket
	rates               map[string]*bucket
	queue               []*request
	wake                chan struct{}
	scheduling          bool
}

func New() *Manager {
	return &Manager{ips: map[string]int{}, users: map[string]int{}, writers: map[string]bool{}, rates: map[string]*bucket{}, wake: make(chan struct{}, 1)}
}
func (m *Manager) Session(ip string, l config.Limits) (func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sessions >= l.MaxSessions || m.ips[ip] >= l.PerIP {
		return nil, ErrLimit
	}
	m.sessions++
	m.ips[ip]++
	var once sync.Once
	return func() {
		once.Do(func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.sessions--
			m.ips[ip]--
			if m.ips[ip] == 0 {
				delete(m.ips, ip)
			}
		})
	}, nil
}
func (m *Manager) User(id string, max int) (func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.users[id] >= max {
		return nil, ErrLimit
	}
	m.users[id]++
	var once sync.Once
	return func() {
		once.Do(func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.users[id]--
			if m.users[id] == 0 {
				delete(m.users, id)
				delete(m.rates, id)
			}
		})
	}, nil
}
func (m *Manager) Transfer(max int) (func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.transfers >= max {
		return nil, ErrLimit
	}
	m.transfers++
	var once sync.Once
	return func() { once.Do(func() { m.mu.Lock(); m.transfers--; m.mu.Unlock() }) }, nil
}
func (m *Manager) Lock(paths ...string) (func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range paths {
		for held := range m.writers {
			sep := string(os.PathSeparator)
			if p == held || strings.HasPrefix(p, held+sep) || strings.HasPrefix(held, p+sep) {
				return nil, errors.New("file or child is busy")
			}
		}
	}
	for _, p := range paths {
		m.writers[p] = true
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			for _, p := range paths {
				delete(m.writers, p)
			}
		})
	}, nil
}
func (m *Manager) ActiveTransfers() int { m.mu.Lock(); defer m.mu.Unlock(); return m.transfers }
