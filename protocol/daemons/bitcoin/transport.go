package bitcoin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	"github.com/cosmos/cosmos-sdk/client"
	clienttx "github.com/cosmos/cosmos-sdk/client/tx"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/certification"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ErrAwaitingCommit = errors.New("BTC proof broadcast; waiting for committed receipt")

type BroadcastSDKMessage func(context.Context, sdk.Msg) error

// SDKTransport is opt-in. The node has no default SDK signing authority.
// Its owner must serialize the configured account, including manual writes.
type SDKTransport struct {
	Sender    string
	Query     btc.QueryClient
	Broadcast BroadcastSDKMessage
}

func decodeWork(raw []byte, to any) error {
	if len(raw) == 0 || len(raw) > 2<<20 {
		return outbox.ErrState
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(to); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return outbox.ErrState
	}
	return nil
}

func (t SDKTransport) Message(item outbox.Item) (sdk.Msg, error) {
	if _, err := sdk.AccAddressFromBech32(t.Sender); err != nil {
		return nil, err
	}
	switch item.Kind {
	case outbox.Header:
		var work outbox.HeaderWork
		if err := decodeWork(item.Payload, &work); err != nil {
			return nil, err
		}
		expected, err := outbox.HeaderItem(work.Genesis, work.Height, work.Hash, work.Header)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(expected.Identity, item.Identity) {
			return nil, outbox.ErrState
		}
		return &btc.MsgSubmitHeaders{Sender: t.Sender, Network: "regtest", RuleVersion: 1, Headers: [][]byte{bytes.Clone(work.Header)}}, nil
	case outbox.TxEvidence:
		var work certification.EvidenceWork
		if err := decodeWork(item.Payload, &work); err != nil {
			return nil, err
		}
		if work.Genesis != *chaincfg.RegressionNetParams.GenesisHash || work.RuleVersion != 1 {
			return nil, outbox.ErrState
		}
		p := work.Evidence
		if len(p.RawTx) < 10 || len(p.RawTx) > 100<<10 || len(p.Siblings) > 32 {
			return nil, outbox.ErrState
		}
		expected := append(bytes.Clone(work.Genesis[:]), p.BlockHash[:]...)
		expected = binary.BigEndian.AppendUint32(expected, p.TxIndex)
		expected = append(expected, p.TxID[:]...)
		if !bytes.Equal(expected, item.Identity) {
			return nil, outbox.ErrState
		}
		var tx wire.MsgTx
		r := bytes.NewReader(p.RawTx)
		if err := tx.Deserialize(r); err != nil {
			return nil, err
		}
		if r.Len() != 0 || tx.TxHash() != p.TxID {
			return nil, outbox.ErrState
		}
		msg := &btc.MsgSubmitTxEvidence{Sender: t.Sender, Network: "regtest", RuleVersion: 1, BitcoinGenesis: bytes.Clone(work.Genesis[:]), BlockHash: bytes.Clone(p.BlockHash[:]), TxIndex: p.TxIndex, RawTx: bytes.Clone(p.RawTx)}
		for _, s := range p.Siblings {
			msg.MerkleSiblings = append(msg.MerkleSiblings, bytes.Clone(s[:]))
		}
		return msg, msg.ValidateBasic()
	default:
		return nil, outbox.ErrObsolete
	}
}
func (t SDKTransport) Check(ctx context.Context, item outbox.Item) error {
	msg, err := t.Message(item)
	if err != nil {
		return err
	}
	if t.Query == nil {
		return errors.New("SDK query adapter required")
	}
	if proof, ok := msg.(*btc.MsgSubmitTxEvidence); ok {
		h, err := t.Query.Header(ctx, &btc.QueryHeaderRequest{Hash: proof.BlockHash})
		if err != nil {
			return err
		}
		if !h.Ready || !h.Canonical || h.Confirmations < 2 {
			return outbox.ErrDeferred
		}
	}
	return nil
}
func (t SDKTransport) Receipt(ctx context.Context, item outbox.Item) ([]byte, bool, error) {
	msg, err := t.Message(item)
	if err != nil {
		return nil, false, err
	}
	if t.Query == nil {
		return nil, false, errors.New("SDK query adapter required")
	}
	var receipt any
	switch m := msg.(type) {
	case *btc.MsgSubmitHeaders:
		var h wire.BlockHeader
		if err = h.Deserialize(bytes.NewReader(m.Headers[0])); err != nil {
			return nil, false, err
		}
		id := h.BlockHash()
		found, e := t.Query.Header(ctx, &btc.QueryHeaderRequest{Hash: id[:]})
		if status.Code(e) == codes.NotFound {
			return nil, false, nil
		}
		if e != nil {
			return nil, false, e
		}
		if !found.Canonical || !bytes.Equal(found.Header, m.Headers[0]) {
			return nil, false, outbox.ErrDeferred
		}
		receipt = struct {
			State string
			Hash  []byte
		}{"HeaderAccepted", id[:]}
	case *btc.MsgSubmitTxEvidence:
		var tx wire.MsgTx
		if e := tx.Deserialize(bytes.NewReader(m.RawTx)); e != nil {
			return nil, false, e
		}
		id := tx.TxHash()
		ref := &btc.TxEvidenceRef{BitcoinGenesis: m.BitcoinGenesis, BlockHash: m.BlockHash, TxIndex: m.TxIndex, Txid: id[:]}
		found, e := t.Query.TxEvidence(ctx, &btc.QueryTxEvidenceRequest{Network: "regtest", Ref: ref})
		if status.Code(e) == codes.NotFound {
			return nil, false, nil
		}
		if e != nil {
			return nil, false, e
		}
		if !found.Evidence.Canonical || !found.Evidence.Confirmed || found.Evidence.IssuanceReady {
			return nil, false, outbox.ErrDeferred
		}
		// Shared identity is non-witness txid. Compare committed audit bytes without
		// asserting that witness variants grant extra authority.
		var committed wire.MsgTx
		r := bytes.NewReader(found.Evidence.RawTx)
		if e := committed.Deserialize(r); e != nil || r.Len() != 0 || committed.TxHash() != id {
			return nil, false, outbox.ErrState
		}
		if !bytes.Equal(found.Evidence.Ref.BitcoinGenesis, ref.BitcoinGenesis) || !bytes.Equal(found.Evidence.Ref.BlockHash, ref.BlockHash) || !bytes.Equal(found.Evidence.Ref.Txid, ref.Txid) || found.Evidence.Ref.TxIndex != ref.TxIndex {
			return nil, false, outbox.ErrState
		}
		receipt = struct {
			State   string
			Ref     btc.TxEvidenceRef
			RawHash [32]byte
		}{"ProofStored", found.Evidence.Ref, sha256.Sum256(found.Evidence.RawTx)}
	}
	raw, err := json.Marshal(receipt)
	return raw, err == nil, err
}
func (t SDKTransport) Submit(ctx context.Context, item outbox.Item) ([]byte, error) {
	if err := t.Check(ctx, item); err != nil {
		return nil, err
	}
	if t.Broadcast == nil {
		return nil, errors.New("explicit SDK signer required")
	}
	msg, err := t.Message(item)
	if err != nil {
		return nil, err
	}
	if err = t.Broadcast(ctx, msg); err != nil {
		return nil, err
	}
	// CheckTx/HTTP success is never an acknowledgement. Query state next tick.
	return nil, ErrAwaitingCommit
}

// SDKBroadcaster uses the supplied SDK keyring and factory, never a BTC key or
// an exec-based CLI. A positive gas budget and explicit fees are caller policy.
func SDKBroadcaster(c client.Context, factory clienttx.Factory) BroadcastSDKMessage {
	return func(ctx context.Context, msg sdk.Msg) error {
		if c.Keyring == nil || c.Client == nil || c.FromName == "" || factory.Gas() == 0 {
			return errors.New("explicit online SDK keyring/account/gas required")
		}
		local := c.WithCmdContext(ctx)
		f, err := factory.WithAccountRetriever(authtypes.AccountRetriever{}).WithKeybase(c.Keyring).WithTxConfig(c.TxConfig).WithChainID(c.ChainID).WithAccountNumber(0).WithSequence(0).Prepare(local)
		if err != nil {
			return err
		}
		builder, err := f.BuildUnsignedTx(msg)
		if err != nil {
			return err
		}
		if err = clienttx.Sign(ctx, f, c.FromName, builder, true); err != nil {
			return err
		}
		raw, err := c.TxConfig.TxEncoder()(builder.GetTx())
		if err != nil {
			return err
		}
		response, err := c.Client.BroadcastTxSync(ctx, raw)
		if err != nil {
			return err
		}
		if response.Code != 0 {
			return errors.New("SDK CheckTx rejected BTC submission")
		}
		return nil
	}
}
