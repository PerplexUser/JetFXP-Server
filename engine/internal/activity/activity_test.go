package activity

import (
	"jetfxp/server/internal/config"
	"os"
	"path/filepath"
	"testing"
)

func TestMetadataDebugAndRotation(t *testing.T) {
	dir := t.TempDir()
	h := New(dir)
	h.Configure(config.Logging{MaxMiB: 1, Archives: 2})
	h.Log("Debug", "Hidden", "", "", "", "synthetic debug message")
	_, events, _, _, _ := h.Snapshot()
	if len(events) != 0 {
		t.Fatal("debug enabled by default")
	}
	sid := h.Add("127.0.0.1", "Ftp", false, func() {})
	h.Update(sid, func(s *Session) {
		s.User = "test"
		s.TransferID = "transfer"
		s.FxpRole = "Source"
		s.FxpPeer = "192.168.10.2"
	})
	for i := 0; i < 4; i++ {
		if e := os.WriteFile(filepath.Join(dir, "activity.jsonl"), make([]byte, 1024*1024), 0600); e != nil {
			t.Fatal(e)
		}
		h.Log("Info", "TransferStarted", sid, "", "", "/synthetic")
	}
	_, events, warning, _, _ := h.Snapshot()
	if warning != "" || len(events) != 4 {
		t.Fatal(warning, len(events))
	}
	e := events[0]
	if e.Protocol != "Ftp" || e.TransferID != "transfer" || e.FxpRole != "Source" || e.IP != "127.0.0.1" {
		t.Fatal("missing metadata", e)
	}
	if _, err := os.Stat(filepath.Join(dir, "activity.jsonl.3")); !os.IsNotExist(err) {
		t.Fatal("archive limit")
	}
	h.Configure(config.Logging{MaxMiB: 1, Archives: 1, Debug: true})
	if _, err := os.Stat(filepath.Join(dir, "activity.jsonl.2")); !os.IsNotExist(err) {
		t.Fatal("old archive retained")
	}
}
