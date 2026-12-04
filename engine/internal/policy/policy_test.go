package policy

import (
	"jetfxp/server/internal/config"
	"testing"
)

func TestRejectHostilePaths(t *testing.T) {
	for _, p := range []string{"../secret", "/../../x", `C:\Windows\win.ini`, `//server/share`, `/file:stream`, `/CON.txt`, `/com1`, `/name.`, `/name `, "/a\x00b", "/a\nb", `/a\..\b`, `/x?y`, string([]byte{255})} {
		if v, e := Path("/", p); e == nil {
			t.Errorf("accepted %q as %s", p, v)
		}
	}
	for _, p := range []string{"/ä space/file.part", "/folder/../data", "/a+b", "/COM10"} {
		if _, e := Path("/", p); e != nil {
			t.Errorf("rejected %q", p)
		}
	}
}
func TestRightsPrecedenceAndTraversal(t *testing.T) {
	g := config.Group{ID: config.ID(), Name: "Readers", Rules: config.FullRules()}
	u := config.User{GroupID: g.ID, Rules: []config.Rule{{Path: "/secret", Inherit: true, Rights: map[string]string{"read": "Deny"}}, {Path: "/secret/allowed", Rights: map[string]string{"read": "Allow"}}}}
	c := config.Defaults()
	c.Groups = []config.Group{g}
	if e := Check(c, u, "/secret/file", "read"); e == nil {
		t.Fatal("deny bypass")
	}
	if e := Check(c, u, "/secret/allowed", "read"); e != nil {
		t.Fatal(e)
	}
	u.Rules = append(u.Rules, config.Rule{Path: "/secret", Rights: map[string]string{"traverse": "Deny"}})
	if e := Check(c, u, "/secret/allowed", "read"); e == nil {
		t.Fatal("ancestor traversal bypass")
	}
}
