package p2p

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
)

// A peer knowing the transaction, or disconnecting after receiving it, cannot
// provide an acceptance acknowledgement. Both paths must remain uncertain.
func TestSenderUncertainDeliveryCancelsAndJoins(t *testing.T) {
	for _, request := range []bool{false, true} {
		name := "no-getdata"
		if request {
			name = "after-witness-without-pong"
		}
		t.Run(name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			ready := make(chan struct{})
			peerDone := make(chan struct{})
			go func() {
				defer close(peerDone)
				c, err := ln.Accept()
				if err != nil {
					return
				}
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(3 * time.Second))
				if _, _, err = wire.ReadMessage(c, wire.ProtocolVersion, wire.TestNet); err != nil {
					return
				}
				na := wire.NewNetAddressIPPort(net.ParseIP("127.0.0.1"), 18444, wire.SFNodeWitness)
				v := wire.NewMsgVersion(na, na, 56789, 0)
				v.Services = wire.SFNodeWitness
				if wire.WriteMessage(c, v, wire.ProtocolVersion, wire.TestNet) != nil ||
					wire.WriteMessage(c, wire.NewMsgVerAck(), wire.ProtocolVersion, wire.TestNet) != nil {
					return
				}
				for {
					_, msg, _, err := wire.ReadMessageWithEncodingN(c, wire.ProtocolVersion, wire.TestNet, wire.WitnessEncoding)
					if err != nil {
						return
					}
					if inv, ok := msg.(*wire.MsgInv); ok {
						if !request {
							close(ready)
							continue
						}
						get := wire.NewMsgGetData()
						for _, item := range inv.InvList {
							_ = get.AddInvVect(wire.NewInvVect(wire.InvTypeWitnessTx, &item.Hash))
						}
						if wire.WriteMessage(c, get, wire.ProtocolVersion, wire.TestNet) != nil {
							return
						}
					}
					if _, ok := msg.(*wire.MsgTx); ok {
						close(ready)
					}
					// Deliberately do not answer Ping; cancellation must close us.
				}
			}()
			sender, err := NewSender([]string{ln.Addr().String()}, &chaincfg.RegressionNetParams)
			if err != nil {
				t.Fatal(err)
			}
			defer sender.Close(context.Background())
			tx := wire.NewMsgTx(2)
			tx.AddTxIn(&wire.TxIn{Witness: wire.TxWitness{[]byte{1}}})
			tx.AddTxOut(wire.NewTxOut(1, []byte{0x51}))
			var raw bytes.Buffer
			if err := tx.Serialize(&raw); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan struct{})
			go func() {
				defer close(done)
				out, err := sender.Submit(ctx, raw.Bytes())
				if err == nil || out.Class == "written" || out.Class == "already_exists" {
					t.Errorf("uncertain delivery reported success: %+v %v", out, err)
				}
			}()
			select {
			case <-ready:
			case <-time.After(2 * time.Second):
				t.Fatal("peer did not reach the intended cancellation boundary")
			}
			cancel()
			for _, ch := range []<-chan struct{}{done, peerDone} {
				select {
				case <-ch:
				case <-time.After(time.Second):
					t.Fatal("cancellation did not join the owned connection")
				}
			}
		})
	}
}
