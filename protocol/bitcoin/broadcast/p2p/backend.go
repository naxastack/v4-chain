package p2p

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	peer "github.com/dydxprotocol/v4-chain/protocol/bitcoin/third_party/btcdpeer"
)

const MaxRawTransaction = 8192

type Outcome struct {
	TxID  chainhash.Hash
	Class string
}
type Sender struct {
	peers   []string
	params  *chaincfg.Params
	mu      sync.Mutex
	active  sync.Mutex
	closed  bool
	cancel  context.CancelFunc
	ctx     context.Context
	workers sync.WaitGroup
	next    int
}

func NewSender(peers []string, params *chaincfg.Params) (*Sender, error) {
	if params == nil || params.Net != wire.TestNet {
		return nil, errors.New("broadcast admission is regtest only")
	}
	if len(peers) < 1 || len(peers) > 2 {
		return nil, errors.New("one or two broadcast peers required")
	}
	for _, addr := range peers {
		host, port, e := net.SplitHostPort(addr)
		if e != nil {
			return nil, e
		}
		ip := net.ParseIP(host)
		p, e := strconv.ParseUint(port, 10, 16)
		if ip == nil || !ip.IsLoopback() || e != nil || p == 0 {
			return nil, fmt.Errorf("numeric loopback peer required: %s", addr)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Sender{peers: append([]string(nil), peers...), params: params, ctx: ctx, cancel: cancel}, nil
}
func (s *Sender) Submit(parent context.Context, raw []byte) (out Outcome, err error) {
	out.Class = "unreachable"
	if len(raw) == 0 || len(raw) > MaxRawTransaction {
		return out, errors.New("signed transaction size outside budget")
	}
	var tx wire.MsgTx
	reader := bytes.NewReader(raw)
	if e := tx.Deserialize(reader); e != nil {
		return out, e
	}
	if reader.Len() != 0 || len(tx.TxIn) == 0 || len(tx.TxOut) == 0 {
		return out, errors.New("invalid signed transaction encoding")
	}
	var canonical bytes.Buffer
	if e := tx.Serialize(&canonical); e != nil || !bytes.Equal(raw, canonical.Bytes()) {
		return out, errors.New("noncanonical signed transaction")
	}
	out.TxID = tx.TxHash()
	if !s.active.TryLock() {
		return out, errors.New("broadcast attempt already active")
	}
	defer s.active.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		out.Class = "closed"
		return out, net.ErrClosed
	}
	addr := s.peers[s.next%len(s.peers)]
	s.next++
	s.workers.Add(1)
	s.mu.Unlock()
	defer s.workers.Done()
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	stopRoot := context.AfterFunc(s.ctx, cancel)
	defer stopRoot()
	dialCtx, dialCancel := context.WithTimeout(ctx, time.Second)
	conn, e := (&net.Dialer{}).DialContext(dialCtx, "tcp", addr)
	dialCancel()
	if e != nil {
		return out, e
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	ready := make(chan struct{}, 1)
	written := make(chan error, 1)
	requested := make(chan struct{}, 1)
	pong := make(chan struct{}, 1)
	barrierNonce, e := wire.RandomUint64()
	if e != nil {
		conn.Close()
		return out, e
	}
	cfg := peer.Config{ChainParams: s.params, Services: wire.SFNodeWitness,
		DisableStallHandler: true, UserAgentName: "naxa-broadcast", UserAgentVersion: "0.1",
		Listeners: peer.MessageListeners{
			OnGetData: func(_ *peer.Peer, msg *wire.MsgGetData) {
				for _, inv := range msg.InvList {
					if inv.Hash == tx.TxHash() && (inv.Type == wire.InvTypeTx || inv.Type == wire.InvTypeWitnessTx) {
						select {
						case requested <- struct{}{}:
						default:
						}
					}
				}
			},
			OnPong: func(_ *peer.Peer, msg *wire.MsgPong) {
				if msg.Nonce == barrierNonce {
					select {
					case pong <- struct{}{}:
					default:
					}
				}
			},
			OnVerAck: func(p *peer.Peer, _ *wire.MsgVerAck) {
				select {
				case ready <- struct{}{}:
				default:
				}
			},
			OnWrite: func(_ *peer.Peer, n int, msg wire.Message, e error) {
				got, ok := msg.(*wire.MsgTx)
				if !ok || got.TxHash() != tx.TxHash() || got.WitnessHash() != tx.WitnessHash() {
					return
				}
				if n == 0 && e == nil {
					e = ioWriteError
				}
				select {
				case written <- e:
				default:
				}
			},
		}}
	p, e := peer.NewOutboundPeer(&cfg, addr)
	if e != nil {
		conn.Close()
		return out, e
	}
	p.AssociateConnection(NewBoundedConn(conn))
	stopped := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-ctx.Done():
			p.Disconnect()
		case <-stopped:
		}
	}()
	defer func() { close(stopped); p.Disconnect(); p.WaitForShutdown(); <-watchDone }()
	handshake := time.NewTimer(2 * time.Second)
	defer handshake.Stop()
	select {
	case <-ctx.Done():
		out.Class = "unknown"
		return out, ctx.Err()
	case <-handshake.C:
		return out, errors.New("bitcoin broadcast handshake timeout")
	case <-ready:
	}
	if p.Services()&wire.SFNodeWitness == 0 {
		return out, errors.New("peer lacks witness support")
	}
	announcement := wire.NewMsgInv()
	_ = announcement.AddInvVect(wire.NewInvVect(wire.InvTypeTx, &out.TxID))
	if e = p.QueueMessageContext(ctx, announcement, nil, wire.WitnessEncoding); e != nil {
		out.Class = "unknown"
		return out, e
	}
	select {
	case <-ctx.Done():
		out.Class = "unknown"
		return out, ctx.Err()
	case <-requested:
	}
	if e = p.QueueMessageContext(ctx, &tx, make(chan struct{}, 1), wire.WitnessEncoding); e != nil {
		out.Class = "unknown"
		return out, e
	}
	select {
	case <-ctx.Done():
		out.Class = "unknown"
		return out, ctx.Err()
	case e = <-written:
		if e != nil {
			out.Class = "unknown"
			return out, e
		}
	}
	// Keep the connection alive through an ordered protocol barrier instead of
	// disconnecting immediately after local Write. Pong is not a mempool ACK.
	if e = p.QueueMessageContext(ctx, wire.NewMsgPing(barrierNonce), nil, wire.WitnessEncoding); e != nil {
		out.Class = "unknown"
		return out, e
	}
	select {
	case <-ctx.Done():
		out.Class = "unknown"
		return out, ctx.Err()
	case <-pong:
		out.Class = "written"
		return out, nil
	}
}

var ioWriteError = errors.New("transaction write completed without bytes")

// Close cancels the owned connection and joins attempts. It never cancels a
// scanner or signs a replacement payment. A caller deadline is reported only
// after owned attempts have actually joined.
func (s *Sender) Close(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	s.cancel()
	s.mu.Unlock()
	s.workers.Wait()
	return ctx.Err()
}
