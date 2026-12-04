package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSharedGoldenStoppedConfig(t *testing.T) {
	raw, err := os.ReadFile("../../../schemas/fixtures/stopped-config.json")
	if err != nil {
		t.Fatal(err)
	}
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if err := Validate(c); err != nil {
		t.Fatal(err)
	}
	if c.SetupCompleted || c.AutoStart || c.Fxp.Enabled || len(c.Users) != 0 {
		t.Fatal("unsafe fixture defaults")
	}
}

func TestCommitRevisionBackupAndCorruption(t *testing.T) {
	d := t.TempDir()
	s, e := Open(d)
	if e != nil {
		t.Fatal(e)
	}
	c := s.Get()
	c.Mode = "Mixed"
	if e = s.Apply(c, c.Revision); e != nil {
		t.Fatal(e)
	}
	if e = s.Apply(c, c.Revision); e == nil {
		t.Fatal("lost update accepted")
	}
	if _, e = os.Stat(filepath.Join(d, "config.json.bak")); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(d, "config.json"), []byte("broken"), 0600)
	if _, e = Open(d); e == nil {
		t.Fatal("corrupt config replaced")
	}
}
func TestUnsafeConfig(t *testing.T) {
	c := Defaults()
	c.PassiveRange.First = 21
	if Validate(c) == nil {
		t.Fatal("privileged passive range")
	}
	c = Defaults()
	c.Fxp.Peers = []Peer{{CIDR: "0.0.0.0/0", Direction: "Active", Ports: PortRange{1024, 65535}}}
	if Validate(c) == nil {
		t.Fatal("FXP wildcard")
	}
	c = Defaults()
	c.SchemaVersion = 99
	if Validate(c) == nil {
		t.Fatal("future schema")
	}
}
func TestSeparateWildcardFamilies(t *testing.T) {
	c := Defaults()
	c.Listeners[0].Bind = []string{"0.0.0.0", "::"}
	if e := Validate(c); e != nil {
		t.Fatal(e)
	}
	c.Listeners = append(c.Listeners, Listener{Type: "Sftp", Port: 22, Bind: []string{"127.0.0.1"}, Enabled: true, TLSMode: "Required"})
	if Validate(c) == nil {
		t.Fatal("overlapping wildcard accepted")
	}
}
