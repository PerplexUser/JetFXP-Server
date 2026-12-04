//go:build testfixture

// Independent, bounded-memory SFTP acceptance client. Never shipped as a product binary.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"os"
	"time"
)

type details struct {
	Host        string `json:"host"`
	Password    string `json:"password"`
	Port        int    `json:"sftpPort"`
	Fingerprint string `json:"sshFingerprint"`
	Size        int64  `json:"size"`
}

var block = func() []byte {
	b := make([]byte, 128*1024)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}()

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func connect(d details) (*ssh.Client, *sftp.Client) {
	cfg := &ssh.ClientConfig{User: "test", Auth: []ssh.AuthMethod{ssh.Password(d.Password)}, Timeout: 30 * time.Second, HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		if ssh.FingerprintSHA256(k) != d.Fingerprint {
			return errors.New("host key mismatch")
		}
		return nil
	}}
	sh, e := ssh.Dial("tcp", net.JoinHostPort(d.Host, fmt.Sprint(d.Port)), cfg)
	must(e)
	cl, e := sftp.NewClient(sh)
	must(e)
	return sh, cl
}
func write(f *sftp.File, start, end int64) {
	for n := start; n < end; {
		size := min(int64(len(block)), end-n)
		w, e := f.Write(block[:size])
		must(e)
		if w != int(size) {
			panic("short write")
		}
		n += int64(w)
	}
}
func main() {
	var d details
	must(json.NewDecoder(io.LimitReader(os.Stdin, 8192)).Decode(&d))
	if d.Size < 1 || d.Host != "127.0.0.1" {
		panic("isolated loopback fixture required")
	}
	start := time.Now()
	sh, c := connect(d)
	f, e := c.OpenFile("/large-sftp.bin", os.O_CREATE|os.O_TRUNC|os.O_WRONLY)
	must(e)
	split := d.Size / 2
	write(f, 0, split)
	must(sh.Close()) // Deliberate disconnect with open remote handle.
	sh, c = connect(d)
	defer sh.Close()
	defer c.Close()
	for n := 0; n < 30; n++ {
		f, e = c.OpenFile("/large-sftp.bin", os.O_WRONLY)
		if e == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	must(e)
	offset, e := f.Seek(split, io.SeekStart)
	must(e)
	if offset != split {
		panic("seek mismatch")
	}
	write(f, split, d.Size)
	must(f.Close())
	f, e = c.Open("/large-sftp.bin")
	must(e)
	h := sha256.New()
	size, e := io.CopyBuffer(h, f, make([]byte, 128*1024))
	must(e)
	if size != d.Size {
		panic("download length mismatch")
	}
	expected := sha256.New()
	for n := int64(0); n < d.Size; {
		s := min(int64(len(block)), d.Size-n)
		expected.Write(block[:s])
		n += s
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if actual != hex.EncodeToString(expected.Sum(nil)) {
		panic("download hash mismatch")
	}
	offset = d.Size - 128*1024
	tail := make([]byte, 128*1024)
	_, e = f.ReadAt(tail, offset)
	must(e)
	if sha256.Sum256(tail) != sha256.Sum256(block) {
		panic("64-bit read mismatch")
	}
	must(f.Close())
	must(c.Remove("/large-sftp.bin"))
	f, e = c.OpenFile("/append.bin", os.O_CREATE|os.O_WRONLY|os.O_TRUNC)
	must(e)
	_, e = f.Write([]byte("abc"))
	must(e)
	must(f.Close())
	f, e = c.OpenFile("/append.bin", os.O_WRONLY|os.O_APPEND)
	must(e)
	_, e = f.Write([]byte("def"))
	must(e)
	must(f.Close())
	f, e = c.Open("/append.bin")
	must(e)
	b, e := io.ReadAll(f)
	must(e)
	must(f.Close())
	if string(b) != "abcdef" {
		panic("append mismatch")
	}
	must(c.Remove("/append.bin"))
	must(json.NewEncoder(os.Stdout).Encode(map[string]any{"protocol": "SFTP", "bytes": d.Size, "resumeOffset": split, "sha256": actual, "append": "PASS", "offset64": "PASS", "seconds": time.Since(start).Seconds()}))
}
