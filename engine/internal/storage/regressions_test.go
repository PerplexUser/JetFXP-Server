package storage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAppendAndFailedClose(t *testing.T) {
	f, share := fixture(t)
	if err := os.WriteFile(filepath.Join(share, "a"), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	h, e := f.Transfer("/a", os.O_WRONLY|os.O_APPEND, 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = h.WriteAt([]byte("def"), 0); e != nil {
		t.Fatal(e)
	}
	if e = h.Close(); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(share, "a"))
	if string(b) != "abcdef" {
		t.Fatalf("append=%q", b)
	}
	h, e = f.Transfer("/a", os.O_WRONLY, 0)
	if e != nil {
		t.Fatal(e)
	}
	h.TransferError(ErrQuota)
	if !errors.Is(h.Close(), ErrQuota) {
		t.Fatal("failed transfer close reported success")
	}
}
func TestExternalQuotaAndDirectoryPages(t *testing.T) {
	f, share := fixture(t)
	f.U.QuotaMiB = 1
	h, e := f.Transfer("/part", os.O_CREATE|os.O_WRONLY, 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = h.Write(make([]byte, 600*1024)); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(share, "external"), make([]byte, 500*1024), 0600); e != nil {
		t.Fatal(e)
	}
	q := f.quota()
	q.mu.Lock()
	q.last = time.Time{}
	q.mu.Unlock()
	if _, e = h.Write([]byte("x")); !errors.Is(e, ErrQuota) {
		t.Fatal("external usage not charged", e)
	}
	h.Close()
	st, e := os.Stat(filepath.Join(share, "part"))
	if e != nil || st.Size() != 600*1024 {
		t.Fatal("partial file lost")
	}
	f.U.QuotaMiB = 0
	for i := 0; i < 300; i++ {
		if e = os.WriteFile(filepath.Join(share, fmt.Sprintf("item-%03d", i)), nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	d, e := f.Directory("/")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	n := 0
	for {
		rows, e := d.Readdir(1000)
		if len(rows) > 128 {
			t.Fatal("unbounded page")
		}
		n += len(rows)
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
	}
	if n != 302 {
		t.Fatal("listing count", n)
	}
}
func TestTransferStallClosesHandle(t *testing.T) {
	f, _ := fixture(t)
	f.C.Limits.TransferSeconds = 1
	h, e := f.Transfer("/stall", os.O_CREATE|os.O_WRONLY, 0)
	if e != nil {
		t.Fatal(e)
	}
	time.Sleep(1300 * time.Millisecond)
	if _, e = h.Write([]byte("late")); e == nil {
		t.Fatal("stalled file remains writable")
	}
}
