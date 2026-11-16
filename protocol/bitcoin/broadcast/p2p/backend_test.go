package p2p

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	"io"
	"net"
	"testing"
	"time"
)

func TestFrameBudgetRejectsBeforePayload(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		h := make([]byte, 24)
		binary.LittleEndian.PutUint32(h[16:], 32<<20)
		_, _ = b.Write(h)
	}()
	c := NewBoundedConn(a)
	h := make([]byte, 24)
	if n, e := c.Read(h); n != 0 || !errors.Is(e, ErrBudget) {
		t.Fatalf("oversize read %d %v", n, e)
	}
	<-done
}
func TestFrameBudgetFragmentation(t *testing.T) {
	var raw bytes.Buffer
	if e := wire.WriteMessage(&raw, wire.NewMsgPing(42), wire.ProtocolVersion, wire.TestNet); e != nil {
		t.Fatal(e)
	}
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go func() { _, _ = b.Write(raw.Bytes()) }()
	c := NewBoundedConn(a)
	out := make([]byte, raw.Len())
	for i := range out {
		if _, e := io.ReadFull(c, out[i:i+1]); e != nil {
			t.Fatal(e)
		}
	}
	if !bytes.Equal(out, raw.Bytes()) {
		t.Fatal("frame changed")
	}
}
func TestSenderRealWitnessWrite(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(&wire.TxIn{Sequence: wire.MaxTxInSequenceNum, Witness: wire.TxWitness{[]byte{1, 2, 3}}})
	tx.AddTxOut(wire.NewTxOut(1, []byte{0x51}))
	var raw bytes.Buffer
	_ = tx.Serialize(&raw)
	received := make(chan *wire.MsgTx, 1)
	errs := make(chan error, 1)
	go func() {
		c, e := ln.Accept()
		if e != nil {
			errs <- e
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		_, _, _, e = wire.ReadMessageWithEncodingN(c, wire.ProtocolVersion, wire.TestNet, wire.WitnessEncoding)
		if e != nil {
			errs <- e
			return
		}
		na := wire.NewNetAddressIPPort(net.ParseIP("127.0.0.1"), 18444, wire.SFNodeWitness)
		v := wire.NewMsgVersion(na, na, 12345, 0)
		v.Services = wire.SFNodeWitness
		if e = wire.WriteMessage(c, v, wire.ProtocolVersion, wire.TestNet); e != nil {
			errs <- e
			return
		}
		if e = wire.WriteMessage(c, wire.NewMsgVerAck(), wire.ProtocolVersion, wire.TestNet); e != nil {
			errs <- e
			return
		}
		for {
			_, msg, _, e := wire.ReadMessageWithEncodingN(c, wire.ProtocolVersion, wire.TestNet, wire.WitnessEncoding)
			if e != nil {
				errs <- e
				return
			}
			if got, ok := msg.(*wire.MsgTx); ok {
				received <- got
			}
			if inv, ok := msg.(*wire.MsgInv); ok {
				request := wire.NewMsgGetData()
				for _, v := range inv.InvList {
					_ = request.AddInvVect(wire.NewInvVect(wire.InvTypeWitnessTx, &v.Hash))
				}
				if e := wire.WriteMessage(c, request, wire.ProtocolVersion, wire.TestNet); e != nil {
					errs <- e
					return
				}
			}
			if ping, ok := msg.(*wire.MsgPing); ok {
				if e := wire.WriteMessage(c, wire.NewMsgPong(ping.Nonce), wire.ProtocolVersion, wire.TestNet); e != nil {
					errs <- e
				}
				return
			}
		}
	}()
	s, e := NewSender([]string{ln.Addr().String()}, &chaincfg.RegressionNetParams)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close(context.Background())
	out, e := s.Submit(context.Background(), raw.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	if out.Class != "written" || out.TxID != tx.TxHash() {
		t.Fatalf("outcome %+v", out)
	}
	select {
	case got := <-received:
		if got.WitnessHash() != tx.WitnessHash() {
			t.Fatal("witness lost")
		}
	case e := <-errs:
		t.Fatal(e)
	case <-time.After(3 * time.Second):
		t.Fatal("no transaction")
	}
}
func TestSenderCancelAndClose(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, e := ln.Accept()
		if e == nil {
			accepted <- c
		}
	}()
	s, e := NewSender([]string{ln.Addr().String()}, &chaincfg.RegressionNetParams)
	if e != nil {
		t.Fatal(e)
	}
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(&wire.TxIn{})
	tx.AddTxOut(wire.NewTxOut(1, []byte{0x51}))
	var raw bytes.Buffer
	_ = tx.Serialize(&raw)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, e := s.Submit(ctx, raw.Bytes()); done <- e }()
	c := <-accepted
	defer c.Close()
	cancel()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("cancellation succeeded")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancel leaked task")
	}
	if e := s.Close(context.Background()); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Submit(context.Background(), raw.Bytes()); e == nil {
		t.Fatal("closed sender sent")
	}
}
func TestSenderRejectsNonLoopback(t *testing.T) {
	for _, p := range []string{"bitcoin.example:8333", "1.2.3.4:8333", "127.0.0.1:0"} {
		if _, e := NewSender([]string{p}, &chaincfg.RegressionNetParams); e == nil {
			t.Fatalf("accepted %s", p)
		}
	}
	if _, e := NewSender([]string{"127.0.0.1:18444"}, &chaincfg.MainNetParams); e == nil {
		t.Fatal("accepted mainnet")
	}
}
