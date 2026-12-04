package ftpserver

import (
	"crypto/tls"
	"net"
	"time"
)

// JetFXP-specific, fail-closed per-session hooks. See docs/PROTOCOL_PATCHES.md.
type SessionPolicy interface {
	CheckCommand(ClientContext, string, string) *AnswerCommand
	CheckDataAddress(ClientContext, *net.TCPAddr, DataChannel) error
	SessionTLS(ClientContext) (*tls.Config, error)
}

func (c *clientHandler) sessionTLS() (*tls.Config, error) {
	if p, ok := c.server.driver.(SessionPolicy); ok {
		return p.SessionTLS(c)
	}
	return c.server.driver.GetTLSConfig()
}
func (c *clientHandler) AbortTransfer() { _ = c.handleABOR("") }

type progressConn struct {
	net.Conn
	timeout time.Duration
}

func (c *progressConn) Read(p []byte) (int, error) {
	_ = c.Conn.SetReadDeadline(time.Now().Add(c.timeout))
	return c.Conn.Read(p)
}
func (c *progressConn) Write(p []byte) (int, error) {
	_ = c.Conn.SetWriteDeadline(time.Now().Add(c.timeout))
	return c.Conn.Write(p)
}
