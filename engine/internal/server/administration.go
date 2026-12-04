package server

import (
	"errors"
	"fmt"
	"jetfxp/server/internal/config"
	"net"
	"net/netip"
	"reflect"
)

func requiresRestart(a, b config.Config) bool {
	clear := func(c config.Config) config.Config {
		c.Users, c.Groups, c.Mode, c.Revision = nil, nil, "", 0
		c.AutoStart, c.Logging = false, config.Logging{}
		return c
	}
	return !reflect.DeepEqual(clear(a), clear(b))
}
func (e *Engine) RequiresRestart(c config.Config) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state == "Running" && requiresRestart(e.Store.Get(), c)
}

func (e *Engine) RecoverBackup() error {
	c, err := e.Store.RecoveryCandidate()
	if err != nil {
		return err
	}
	return e.RecoverConfiguration(c)
}
func (e *Engine) RecoverConfiguration(c config.Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != "RecoveryRequired" {
		return errors.New("recovery is not required")
	}
	if c.SetupCompleted {
		if err := e.Validate(c); err != nil {
			return err
		}
	}
	if err := e.Store.Recover(c); err != nil {
		return err
	}
	e.state, e.lastError = "Stopped", ""
	e.publishState()
	e.Hub.Configure(c.Logging)
	e.Hub.Log("Warning", "ConfigurationRecovered", "", "", "", "Validated backup restored; listeners and autostart remain stopped")
	return nil
}

// TestBindings takes no connections and always releases all sockets. Existing
// running listeners are never interrupted to perform a test.
func (e *Engine) TestBindings(c config.Config) ([]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != "Stopped" && e.state != "Error" {
		return nil, errors.New("stop listeners before testing bindings")
	}
	if err := config.Validate(c); err != nil {
		return nil, err
	}
	var opened []net.Listener
	defer func() {
		for _, l := range opened {
			_ = l.Close()
		}
	}()
	var addresses []string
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
				return nil, fmt.Errorf("%s %s: address unavailable or port already in use", def.Type, binding)
			}
			opened = append(opened, l)
			addresses = append(addresses, def.Type+" "+binding)
		}
	}
	if len(opened) == 0 {
		return nil, errors.New("enable at least one listener")
	}
	return addresses, nil
}
