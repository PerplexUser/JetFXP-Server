package platform

import (
	"bytes"
	"context"
	"io"
	"jetfxp/server/internal/config"
	"testing"
	"time"

	winio "github.com/Microsoft/go-winio"
)

func TestNativeDPAPIAndPipeToken(t *testing.T) {
	clear := []byte("synthetic non-secret DPAPI fixture")
	encrypted, err := Protect(clear)
	if err != nil || bytes.Equal(clear, encrypted) {
		t.Fatal("DPAPI protect", err)
	}
	got, err := Unprotect(encrypted)
	if err != nil || !bytes.Equal(clear, got) {
		t.Fatal("DPAPI roundtrip", err)
	}
	dir := t.TempDir()
	if err := SecureDir(dir); err != nil {
		t.Fatal(err)
	}
	id := config.ID()
	listener, err := ListenIPC(dir, id)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if other, err := ListenIPC(dir, id); err == nil {
		other.Close()
		t.Fatal("pipe squatting permitted")
	}
	result := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			result <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		_, err = io.ReadFull(conn, make([]byte, 1))
		if err == nil {
			err = ValidateIPC(conn)
		}
		result <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := winio.DialPipeContext(ctx, `\\.\pipe\JetFXP-Server.`+id+`.v1`)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err = conn.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("pipe token timeout")
	}
}
