// Package testutil implements bounded in-memory byte transports for protocol unit tests.
// It deliberately opens no OS sockets. It is not a substitute for TCP/Windows interoperability tests.
package testutil

import (
	"io"
	"net"
	"os"
	"sync"
	"time"
)

type shared struct {
	done chan struct{}
	once sync.Once
}
type conn struct {
	shared                      *shared
	rx, tx                      chan []byte
	buf                         []byte
	mu                          sync.Mutex
	readDeadline, writeDeadline time.Time
	port                        int
}

func Pair() (net.Conn, net.Conn) {
	a, b := make(chan []byte, 128), make(chan []byte, 128)
	s := &shared{done: make(chan struct{})}
	return &conn{shared: s, rx: a, tx: b, port: 30000}, &conn{shared: s, rx: b, tx: a, port: 40000}
}
func (c *conn) Read(p []byte) (int, error) {
	if len(c.buf) == 0 {
		c.mu.Lock()
		d := c.readDeadline
		c.mu.Unlock()
		var timeout <-chan time.Time
		var timer *time.Timer
		if !d.IsZero() {
			timer = time.NewTimer(time.Until(d))
			defer timer.Stop()
			timeout = timer.C
		}
		select {
		case b := <-c.rx:
			c.buf = b
		case <-c.shared.done:
			return 0, io.EOF
		case <-timeout:
			return 0, os.ErrDeadlineExceeded
		}
	}
	n := copy(p, c.buf)
	c.buf = c.buf[n:]
	return n, nil
}
func (c *conn) Write(p []byte) (int, error) {
	b := append([]byte{}, p...)
	c.mu.Lock()
	d := c.writeDeadline
	c.mu.Unlock()
	var timeout <-chan time.Time
	var timer *time.Timer
	if !d.IsZero() {
		timer = time.NewTimer(time.Until(d))
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case c.tx <- b:
		return len(p), nil
	case <-c.shared.done:
		return 0, io.ErrClosedPipe
	case <-timeout:
		return 0, os.ErrDeadlineExceeded
	}
}
func (c *conn) Close() error        { c.shared.once.Do(func() { close(c.shared.done) }); return nil }
func (c *conn) LocalAddr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: c.port} }
func (c *conn) RemoteAddr() net.Addr {
	p := 30000
	if c.port == 30000 {
		p = 40000
	}
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p}
}
func (c *conn) SetDeadline(d time.Time) error {
	c.mu.Lock()
	c.readDeadline = d
	c.writeDeadline = d
	c.mu.Unlock()
	return nil
}
func (c *conn) SetReadDeadline(d time.Time) error {
	c.mu.Lock()
	c.readDeadline = d
	c.mu.Unlock()
	return nil
}
func (c *conn) SetWriteDeadline(d time.Time) error {
	c.mu.Lock()
	c.writeDeadline = d
	c.mu.Unlock()
	return nil
}
