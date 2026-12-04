package auth

import (
	"jetfxp/server/internal/config"
	"net/netip"
	"sync"
	"testing"
)

func TestConcurrentSuccessAndFailedAttemptBan(t *testing.T) {
	c := config.Defaults()
	p := "synthetic concurrent password"
	hash, err := Hash(p)
	if err != nil {
		t.Fatal(err)
	}
	c.Users = []config.User{{ID: config.ID(), Login: "tester", Enabled: true, AuthMode: "Password", PasswordHash: hash, Protocols: []string{"Sftp"}}}
	a := New()
	ip := netip.MustParseAddr("::ffff:127.0.0.1")
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := a.Authenticate(c, "tester", p, nil, ip, "Sftp"); e != nil {
				t.Error("successful concurrent login rejected", e)
			}
		}()
	}
	wg.Wait()
	for i := 0; i < 5; i++ {
		if _, e := a.Authenticate(c, "tester", "wrong", nil, ip, "Sftp"); e == nil {
			t.Fatal("wrong password accepted")
		}
	}
	if _, e := a.Authenticate(c, "tester", p, nil, netip.MustParseAddr("127.0.0.1"), "Sftp"); e == nil {
		t.Fatal("five-failure ban bypassed")
	}
}
