package p2p

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
)

// ErrBudget is returned before an oversized frame reaches the wire decoder.
var ErrBudget = errors.New("bitcoin broadcast connection budget exceeded")

const MaxIncomingPayload = 4096
const MaxConnectionBytes = 64 << 10
const MaxIncomingMessages = 32

// BoundedConn admits a complete frame header before exposing it to a decoder.
// There is one reader and one writer, as required by the owned peer.
type BoundedConn struct {
	net.Conn
	header       [24]byte
	headerPos    int
	remaining    uint32
	messages     int
	readBytes    int
	writtenBytes int
}

func NewBoundedConn(conn net.Conn) *BoundedConn { return &BoundedConn{Conn: conn, headerPos: 24} }
func (c *BoundedConn) read(p []byte) (int, error) {
	if c.readBytes >= MaxConnectionBytes {
		return 0, ErrBudget
	}
	if len(p) > MaxConnectionBytes-c.readBytes {
		p = p[:MaxConnectionBytes-c.readBytes]
	}
	n, e := c.Conn.Read(p)
	c.readBytes += n
	return n, e
}

type budgetReader struct{ c *BoundedConn }

func (r budgetReader) Read(p []byte) (int, error) { return r.c.read(p) }
func (c *BoundedConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if c.headerPos == 24 && c.remaining == 0 {
		if c.messages >= MaxIncomingMessages {
			return 0, ErrBudget
		}
		if _, e := io.ReadFull(budgetReader{c}, c.header[:]); e != nil {
			return 0, e
		}
		length := binary.LittleEndian.Uint32(c.header[16:20])
		if length > MaxIncomingPayload || int(length) > MaxConnectionBytes-c.readBytes {
			return 0, ErrBudget
		}
		c.remaining = length
		c.headerPos = 0
		c.messages++
	}
	if c.headerPos < 24 {
		n := copy(p, c.header[c.headerPos:])
		c.headerPos += n
		return n, nil
	}
	if len(p) > int(c.remaining) {
		p = p[:int(c.remaining)]
	}
	n, e := c.read(p)
	c.remaining -= uint32(n)
	return n, e
}
func (c *BoundedConn) Write(p []byte) (int, error) {
	if len(p) > MaxConnectionBytes-c.writtenBytes {
		return 0, ErrBudget
	}
	n, e := c.Conn.Write(p)
	c.writtenBytes += n
	return n, e
}
