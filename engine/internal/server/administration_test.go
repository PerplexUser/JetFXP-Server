package server

import (
	"jetfxp/server/internal/config"
	"testing"
	"time"
)

func TestStatusDoesNotWaitForLifecycle(t *testing.T) {
	s, e := config.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	engine := New(s)
	engine.mu.Lock()
	defer engine.mu.Unlock()
	engine.state = "Stopping"
	engine.publishState()
	done := make(chan Status, 1)
	go func() { done <- engine.Status() }()
	select {
	case v := <-done:
		if v.State != "Stopping" {
			t.Fatal(v.State)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("status blocked by lifecycle")
	}
}
func TestLiveConfigurationDoesNotRestartListeners(t *testing.T) {
	a := config.Defaults()
	b := config.Defaults()
	b.InstanceID = a.InstanceID
	b.Mode = "Mixed"
	b.AutoStart = true
	b.Logging.Debug = true
	b.Users = []config.User{{Login: "new"}}
	if requiresRestart(a, b) {
		t.Fatal("account/logging/startup changes restart listeners")
	}
	b.Listeners[0].Port++
	if !requiresRestart(a, b) {
		t.Fatal("listener port change must restart")
	}
}
