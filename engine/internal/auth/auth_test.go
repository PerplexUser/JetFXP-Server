package auth

import (
	"jetfxp/server/internal/config"
	"net/netip"
	"strings"
	"testing"
)

func TestPasswordHashAndAuthentication(t *testing.T) {
	p := "synthetic test password ✓"
	a, e := Hash(p)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := Hash(p)
	if a == b || strings.Contains(a, p) || !Verify(a, p) || Verify(a, p+"wrong") {
		t.Fatal("hash invariant failed")
	}
	c := config.Defaults()
	u := config.User{ID: config.ID(), Login: "Alice", Enabled: true, AuthMode: "Password", PasswordHash: a, Protocols: []string{"Sftp"}}
	c.Users = []config.User{u}
	auth := New()
	if _, e = auth.Authenticate(c, "ALICE", p, nil, netip.MustParseAddr("127.0.0.1"), "Sftp"); e != nil {
		t.Fatal(e)
	}
	c.Users[0].Enabled = false
	if _, e = auth.Authenticate(c, "Alice", p, nil, netip.MustParseAddr("127.0.0.1"), "Sftp"); e == nil {
		t.Fatal("disabled login")
	}
}
