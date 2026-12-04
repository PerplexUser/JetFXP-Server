package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDamagedConfigurationRecovery(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	c := s.Get()
	c.AutoStart = true
	if e = s.Apply(c, c.Revision); e != nil {
		t.Fatal(e)
	}
	bad := []byte("{damaged")
	if e = os.WriteFile(filepath.Join(dir, "config.json"), bad, 0600); e != nil {
		t.Fatal(e)
	}
	s, e = OpenForAdministration(dir)
	if e != nil || s.RecoveryError() == "" {
		t.Fatal("recovery mode missing", e)
	}
	if e = s.Apply(s.Get(), s.Get().Revision); e == nil {
		t.Fatal("ordinary write replaced corrupt original")
	}
	backup, e := s.RecoveryCandidate()
	if e != nil {
		t.Fatal(e)
	}
	if backup.AutoStart {
		t.Fatal("recovery autostart")
	}
	if e = s.Recover(backup); e != nil {
		t.Fatal(e)
	}
	if s.Get().AutoStart || s.RecoveryError() != "" {
		t.Fatal("unsafe recovery state")
	}
	preserved, _ := filepath.Glob(filepath.Join(dir, "config.corrupt-*.json"))
	if len(preserved) != 1 {
		t.Fatal("original not retained")
	}
	b, _ := os.ReadFile(preserved[0])
	if string(b) != string(bad) {
		t.Fatal("original changed")
	}
}
func TestConfigReaderBoundsAndUnknownFields(t *testing.T) {
	for _, s := range []string{strings.Repeat(" ", 1024*1024+1), `{"unknown":true}`, `{} {}`} {
		if _, e := ReadConfig(strings.NewReader(s)); e == nil {
			t.Fatal("invalid input accepted")
		}
	}
}
