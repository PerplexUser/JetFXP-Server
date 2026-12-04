package storage

import (
	"context"
	"jetfxp/server/internal/activity"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/limits"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T) (*FS, string) {
	t.Helper()
	d := t.TempDir()
	share := filepath.Join(d, "share")
	os.Mkdir(share, 0700)
	c := config.Defaults()
	u := config.User{ID: config.ID(), Login: "test", Rules: config.FullRules(), Mounts: []config.Mount{{VirtualPath: "/", PhysicalRoot: share}}}
	f, e := New(c, u, NewManager(limits.New(), activity.New(filepath.Join(d, "logs"))), "test", context.Background())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(f.Close)
	return f, share
}
func TestTransferLockResumeAndQuota(t *testing.T) {
	f, _ := fixture(t)
	a, e := f.Transfer("/first.part", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.Write([]byte("abc")); e != nil {
		t.Fatal(e)
	}
	if _, e = f.Transfer("/first.part", os.O_WRONLY, 0); e == nil {
		t.Fatal("parallel writer")
	}
	if e = f.Rename("/first.part", "/other"); e == nil {
		t.Fatal("rename while writing")
	}
	a.Close()
	a, e = f.Transfer("/first.part", os.O_WRONLY, 3)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.WriteAt([]byte("x"), 4); e == nil {
		t.Fatal("hole allowed")
	}
	a.WriteAt([]byte("d"), 3)
	a.Close()
	if e = f.Rename("/first.part", "/complete"); e != nil {
		t.Fatal(e)
	}
	f.U.QuotaMiB = 1
	a, e = f.Transfer("/big", os.O_WRONLY|os.O_CREATE, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if _, e = a.Write(make([]byte, 1024*1024+1)); e == nil {
		t.Fatal("quota exceeded")
	}
}
func TestLinksCannotEscape(t *testing.T) {
	f, share := fixture(t)
	outside := filepath.Join(t.TempDir(), "secret")
	os.WriteFile(outside, []byte("secret"), 0600)
	if e := os.Link(outside, filepath.Join(share, "hard")); e != nil {
		t.Fatal(e)
	}
	if _, e := f.Open("/hard"); e == nil {
		t.Fatal("hardlink allowed")
	}
	if e := os.Symlink(outside, filepath.Join(share, "link")); e != nil {
		t.Skipf("symlink privilege required: %v", e)
	}
	if _, e := f.Open("/link"); e == nil {
		t.Fatal("symlink allowed")
	}
	xs, e := f.ReadDir("/")
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range xs {
		if x.Name() == "hard" || x.Name() == "link" {
			t.Fatal("unsafe entry exposed")
		}
	}
}
func TestMountAndPermissions(t *testing.T) {
	f, _ := fixture(t)
	f.U.Rules = config.ReadRules()
	if _, e := f.Transfer("/denied", os.O_CREATE|os.O_WRONLY, 0); e == nil {
		t.Fatal("read-only upload")
	}
	if e := f.RemoveDir("/"); e == nil {
		t.Fatal("root removed")
	}
}
