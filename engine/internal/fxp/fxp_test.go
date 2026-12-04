package fxp

import (
	"jetfxp/server/internal/config"
	"net/netip"
	"testing"
)

func TestFxpExplicitPolicy(t *testing.T) {
	c := config.Defaults()
	u := config.User{Fxp: true}
	control := netip.MustParseAddr("192.168.40.10")
	peer := netip.MustParseAddr("192.168.40.30")
	if Allowed(c, u, control, peer, 50000, true, false, nil) == nil {
		t.Fatal("FXP enabled by default")
	}
	c.Fxp = config.Fxp{Enabled: true, Peers: []config.Peer{{CIDR: "192.168.40.30/32", Direction: "Active", Ports: config.PortRange{First: 50000, Last: 50100}}, {CIDR: "192.168.40.30/32", Direction: "Passive"}}}
	if e := Allowed(c, u, control, peer, 50001, true, false, nil); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		port int
		tls  bool
		peer string
	}{{21, false, peer.String()}, {50000, true, peer.String()}, {50000, false, "127.0.0.1"}, {50000, false, "169.254.169.254"}, {50000, false, "192.168.40.31"}} {
		if Allowed(c, u, control, netip.MustParseAddr(tc.peer), tc.port, true, tc.tls, nil) == nil {
			t.Errorf("unsafe peer %#v", tc)
		}
	}
	u.Guest = true
	if Allowed(c, u, control, peer, 50000, true, false, nil) == nil {
		t.Fatal("anonymous FXP")
	}
}
