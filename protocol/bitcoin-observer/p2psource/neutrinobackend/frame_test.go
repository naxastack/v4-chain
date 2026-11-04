package neutrinobackend

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	"io"
	"net"
	"runtime"
	"testing"
	"time"
)

func rawFrame(command string, payload []byte) []byte {
	h := make([]byte, 24)
	binary.LittleEndian.PutUint32(h, uint32(chaincfg.RegressionNetParams.Net))
	copy(h[4:16], command)
	binary.LittleEndian.PutUint32(h[16:], uint32(len(payload)))
	a := sha256.Sum256(payload)
	b := sha256.Sum256(a[:])
	copy(h[20:24], b[:4])
	return append(h, payload...)
}
func framePipe(t *testing.T, raw []byte) *guardedConn {
	t.Helper()
	a, b := net.Pipe()
	_ = a.SetDeadline(time.Now().Add(3 * time.Second))
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer b.Close()
		for len(raw) > 0 {
			n := 3
			if n > len(raw) {
				n = len(raw)
			}
			if _, e := b.Write(raw[:n]); e != nil {
				return
			}
			raw = raw[n:]
		}
	}()
	t.Cleanup(func() { a.Close(); b.Close(); <-done })
	return &guardedConn{Conn: a}
}
func TestFrameGuardRejectsBeforeWireAllocation(t *testing.T) {
	var tx bytes.Buffer
	_ = binary.Write(&tx, binary.LittleEndian, uint32(2))
	tx.Write([]byte{0, 1, 1})
	tx.Write(make([]byte, 36))
	tx.WriteByte(0)
	tx.Write(make([]byte, 4))
	tx.WriteByte(1)
	tx.Write(make([]byte, 8))
	tx.WriteByte(0)
	_ = wire.WriteVarInt(&tx, 0, 4000000)
	var header wire.BlockHeader
	var block bytes.Buffer
	_ = header.Serialize(&block)
	block.WriteByte(1)
	block.Write(tx.Bytes())
	for _, item := range []struct {
		command string
		raw     []byte
	}{{"tx", tx.Bytes()}, {"block", block.Bytes()}} {
		t.Run(item.command, func(t *testing.T) {
			conn := framePipe(t, rawFrame(item.command, item.raw))
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, _, _, e := wire.ReadMessageWithEncodingN(conn, wire.ProtocolVersion, chaincfg.RegressionNetParams.Net, wire.WitnessEncoding)
			runtime.ReadMemStats(&after)
			if e == nil {
				t.Fatal("malformed frame decoded")
			}
			allocated := after.TotalAlloc - before.TotalAlloc
			t.Logf("allocated=%d error=%v", allocated, e)
			if allocated > 1<<20 {
				t.Fatal("upstream expanded malformed vectors")
			}
		})
	}
	oversize := rawFrame("block", nil)
	binary.LittleEndian.PutUint32(oversize[16:], 4000001)
	if _, e := framePipe(t, oversize).Read(make([]byte, 24)); e == nil {
		t.Fatal("oversized declaration accepted")
	}
	if _, e := framePipe(t, rawFrame("tx", []byte{1})).Read(make([]byte, 24)); e == nil {
		t.Fatal("truncated tx accepted")
	}
}
func TestFrameGuardFragmentedValidMessages(t *testing.T) {
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{}, nil, wire.TxWitness{[]byte{1}}))
	tx.AddTxOut(wire.NewTxOut(1, nil))
	block := &wire.MsgBlock{Transactions: []*wire.MsgTx{tx}}
	var raw bytes.Buffer
	for _, msg := range []wire.Message{wire.NewMsgPing(123), block, tx, &wire.MsgVerAck{}, wire.NewMsgPing(456)} {
		if _, e := wire.WriteMessageWithEncodingN(&raw, msg, wire.ProtocolVersion, chaincfg.RegressionNetParams.Net, wire.WitnessEncoding); e != nil {
			t.Fatal(e)
		}
	}
	conn := framePipe(t, raw.Bytes())
	for _, want := range []string{"ping", "block", "tx", "verack", "ping"} {
		_, msg, _, e := wire.ReadMessageWithEncodingN(conn, wire.ProtocolVersion, chaincfg.RegressionNetParams.Net, wire.WitnessEncoding)
		if e != nil || msg.Command() != want {
			t.Fatal(want, e)
		}
	}
	if _, e := io.ReadAll(conn); e != nil {
		t.Fatal(e)
	}
	bad := rawFrame("tx", func() []byte { var b bytes.Buffer; _ = tx.Serialize(&b); return b.Bytes() }())
	bad[20] ^= 1
	_, _, _, e := wire.ReadMessageWithEncodingN(framePipe(t, bad), wire.ProtocolVersion, chaincfg.RegressionNetParams.Net, wire.WitnessEncoding)
	if e == nil {
		t.Fatal("checksum no longer enforced")
	}
}
