package sftp

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	lib "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"io"
	"jetfxp/server/internal/activity"
	"jetfxp/server/internal/auth"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/limits"
	"jetfxp/server/internal/storage"
	"jetfxp/server/internal/testutil"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEncryptedSFTPSubsystemOverMemoryTransport(t *testing.T) { testMemory(t, false) }
func TestPublicKeySFTPSubsystemOverMemoryTransport(t *testing.T) { testMemory(t, true) }
func testMemory(t *testing.T, keyAuth bool) {
	d := t.TempDir()
	root := filepath.Join(d, "share")
	os.Mkdir(root, 0700)
	c := config.Defaults()
	password := "Synthetic SFTP fixture password"
	hash, e := auth.Hash(password)
	if e != nil {
		t.Fatal(e)
	}
	u := config.User{ID: config.ID(), Login: "test", Enabled: true, AuthMode: "Password", PasswordHash: hash, Mounts: []config.Mount{{VirtualPath: "/", PhysicalRoot: root}}, Rules: config.FullRules(), Protocols: []string{"Sftp"}}
	clientMethods := []ssh.AuthMethod{ssh.Password(password)}
	if keyAuth {
		_, private, _ := ed25519.GenerateKey(rand.Reader)
		clientKey, _ := ssh.NewSignerFromKey(private)
		u.AuthMode = "Key"
		u.PasswordHash = ""
		u.PublicKeys = []string{string(ssh.MarshalAuthorizedKey(clientKey.PublicKey()))}
		clientMethods = []ssh.AuthMethod{ssh.PublicKeys(clientKey)}
	}
	c.Users = []config.User{u}
	h := activity.New(filepath.Join(d, "logs"))
	l := limits.New()
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	s := &Server{Config: func() config.Config { return c }, Auth: auth.New(), Storage: storage.NewManager(l, h), Limits: l, Hub: h, Key: signer}
	if e = Init(); e != nil {
		t.Fatal(e)
	}
	client, server := testutil.Pair()
	defer client.Close()
	done := make(chan struct{})
	go func() { s.serve(server); close(done) }()
	client.SetDeadline(time.Now().Add(20 * time.Second))
	cc, chs, reqs, e := ssh.NewClientConn(client, "127.0.0.1:22", &ssh.ClientConfig{User: "test", Auth: clientMethods, HostKeyCallback: ssh.FixedHostKey(signer.PublicKey())})
	if e != nil {
		t.Fatal(e)
	}
	sshClient := ssh.NewClient(cc, chs, reqs)
	defer sshClient.Close()
	if channel, _, e := sshClient.OpenChannel("direct-tcpip", nil); e == nil {
		channel.Close()
		t.Fatal("forwarding allowed")
	}
	channel, _, e := sshClient.OpenChannel("session", nil)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"shell", "exec", "pty-req", "x11-req", "auth-agent-req@openssh.com"} {
		ok, e := channel.SendRequest(kind, true, nil)
		if e != nil || ok {
			t.Fatalf("unexpected %s acceptance: %v", kind, e)
		}
	}
	ok, e := channel.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{"sftp"}))
	if e != nil || !ok {
		t.Fatal("sftp subsystem rejected", e)
	}
	fs, e := lib.NewClientPipe(channel, channel)
	if e != nil {
		t.Fatal(e)
	}
	defer fs.Close()
	payload := bytes.Repeat([]byte("UTF8 ✓ synthetic\x00"), 65536)
	f, e := fs.OpenFile("/Unicode ä.part", os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.Write(payload); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	f, e = fs.Open("/Unicode ä.part")
	if e != nil {
		t.Fatal(e)
	}
	got, e := io.ReadAll(f)
	f.Close()
	if e != nil || !bytes.Equal(got, payload) {
		t.Fatal("SFTP roundtrip mismatch", e)
	}
	if e = fs.Rename("/Unicode ä.part", "/complete"); e != nil {
		t.Fatal(e)
	}
	if _, e = fs.Stat("/../../outside"); e == nil {
		t.Fatal("raw traversal accepted")
	}
	if e = fs.Chmod("/complete", 0777); e == nil {
		t.Fatal("chmod falsely accepted")
	}
	if e = fs.Symlink("/complete", "/link"); e == nil {
		t.Fatal("symlink accepted")
	}
	fs.Remove("/complete")
	fs.Close()
	sshClient.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("session did not close")
	}
}
