package ftp

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	lib "github.com/fclairamb/ftpserverlib"
	"jetfxp/server/internal/activity"
	"jetfxp/server/internal/auth"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/identity"
	"jetfxp/server/internal/limits"
	"jetfxp/server/internal/storage"
	"jetfxp/server/internal/testutil"
	"net"
	"net/textproto"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type oneListener struct {
	conn net.Conn
	mu   sync.Mutex
	done chan struct{}
	once sync.Once
}

func (l *oneListener) Accept() (net.Conn, error) {
	l.mu.Lock()
	if l.conn != nil {
		c := l.conn
		l.conn = nil
		l.mu.Unlock()
		return c, nil
	}
	l.mu.Unlock()
	<-l.done
	return nil, net.ErrClosed
}
func (l *oneListener) Close() error   { l.once.Do(func() { close(l.done) }); return nil }
func (l *oneListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2121} }
func TestFTPControlAndExplicitTLSOverMemoryTransport(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "explicitTLS"}[encrypted], func(t *testing.T) {
			d := t.TempDir()
			root := filepath.Join(d, "share")
			os.Mkdir(root, 0700)
			c := config.Defaults()
			password := "Synthetic FTP fixture password"
			hash, _ := auth.Hash(password)
			u := config.User{ID: config.ID(), Login: "test", Enabled: true, AuthMode: "Password", PasswordHash: hash, Protocols: []string{"Ftp", "Ftps"}, Mounts: []config.Mount{{VirtualPath: "/", PhysicalRoot: root}}, Rules: config.FullRules()}
			c.Users = []config.User{u}
			h := activity.New(filepath.Join(d, "logs"))
			m := limits.New()
			client, peer := testutil.Pair()
			defer client.Close()
			listener := &oneListener{conn: peer, done: make(chan struct{})}
			keys := identity.Store{Dir: filepath.Join(d, "keys")}
			cert, e := keys.Generate("TLS", []string{"localhost"})
			if e != nil {
				t.Fatal(e)
			}
			tc, e := keys.TLS(cert.ID)
			if e != nil {
				t.Fatal(e)
			}
			driver := &Driver{Config: func() config.Config { return c }, Listener: listener, Definition: config.Listener{Type: "Ftp", TLSMode: "Optional"}, TLS: tc, Auth: auth.New(), Storage: storage.NewManager(m, h), Limits: m, Hub: h}
			s := lib.NewFtpServer(driver)
			if e = s.Listen(); e != nil {
				t.Fatal(e)
			}
			go s.Serve()
			defer s.Stop()
			client.SetDeadline(time.Now().Add(10 * time.Second))
			p := textproto.NewConn(client)
			if _, _, e = p.ReadResponse(220); e != nil {
				t.Fatal(e)
			}
			command := func(cmd string, code int) {
				t.Helper()
				if e = p.PrintfLine("%s", cmd); e != nil {
					t.Fatal(e)
				}
				if _, message, e := p.ReadResponse(code); e != nil {
					t.Fatalf("%s: %s %v", cmd, message, e)
				}
			}
			if encrypted {
				command("AUTH TLS", 234)
				trust := tc.Certificates[0].Certificate[0]
				conn := tls.Client(client, &tls.Config{MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12, InsecureSkipVerify: true, VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
					if !bytes.Equal(raw[0], trust) {
						return os.ErrPermission
					}
					return nil
				}})
				if e = conn.HandshakeContext(context.Background()); e != nil {
					t.Fatal(e)
				}
				p = textproto.NewConn(conn)
				command("PBSZ 0", 200)
				command("PROT C", 534)
				command("PROT P", 200)
			}
			command("USER test", 331)
			command("PASS "+password, 230)
			command("TYPE I", 200)
			command("PWD", 257)
			command("MKD folder", 257)
			command("CWD folder", 250)
			command("CWD /../../outside", 550)
			command("PORT 127,0,0,1,0,21", 501)
			command("PORT 192,168,50,20,195,80", 501)
			command("CWD /", 250)
			command("RMD folder", 250)
			command("NOOP", 200)
			command("OPTS HASH SHA-256", 200)
			client.Close()
		})
	}
}
