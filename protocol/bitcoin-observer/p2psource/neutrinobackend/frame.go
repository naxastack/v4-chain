package neutrinobackend

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/blockwire"
	"io"
	"net"
)

// guardedConn preserves framing and leaves checksum/command/network validation
// to upstream wire. Only tx/block vectors are inspected before btcd allocates.
// Close and deadlines delegate directly; there is no additional worker.
type guardedConn struct {
	net.Conn
	header    [24]byte
	pending   []byte
	payload   []byte
	remaining uint32
	fault     error
}

func (c *guardedConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if c.fault != nil {
		return 0, c.fault
	}
	if len(c.pending) > 0 {
		n := copy(p, c.pending)
		c.pending = c.pending[n:]
		return n, nil
	}
	if len(c.payload) > 0 {
		n := copy(p, c.payload)
		c.payload = c.payload[n:]
		if len(c.payload) == 0 {
			c.payload = nil
		}
		return n, nil
	}
	if c.remaining > 0 {
		nmax := len(p)
		if uint64(nmax) > uint64(c.remaining) {
			nmax = int(c.remaining)
		}
		n, e := c.Conn.Read(p[:nmax])
		c.remaining -= uint32(n)
		if e != nil {
			c.fault = e
		}
		return n, e
	}
	if _, e := io.ReadFull(c.Conn, c.header[:]); e != nil {
		c.fault = e
		return 0, e
	}
	length := binary.LittleEndian.Uint32(c.header[16:20])
	command := string(bytes.TrimRight(c.header[4:16], "\x00"))
	if command == "block" || command == "tx" {
		if length > blockwire.MaxBlockBytes {
			c.fault = errors.New("P2P structural payload budget")
			return 0, c.fault
		}
		raw := make([]byte, int(length))
		if _, e := io.ReadFull(c.Conn, raw); e != nil {
			c.fault = e
			return 0, e
		}
		var e error
		if command == "block" {
			_, _, e = blockwire.Scan(raw, nil)
		} else {
			e = blockwire.ValidateTransaction(raw)
		}
		if e != nil {
			c.fault = e
			return 0, e
		}
		c.payload = raw
	} else {
		c.remaining = length
	}
	c.pending = c.header[:]
	n := copy(p, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}
