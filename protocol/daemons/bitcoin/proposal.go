package bitcoin

import (
	"errors"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

type MaterialResolver interface {
	ResolveAdmissionMaterial(sdk.Context, []sdk.Msg) (admission.AcceptedView, []admission.Need, error)
}
type AdmissionRuntime interface {
	LoadAdmissionSnapshot() (*admission.Snapshot, admission.Lifecycle)
	WarmAdmission(admission.AcceptedView, []admission.Need) error
}

// Inspect rejects executable BTC wrappers rather than silently missing a nested
// operation. GetMessages covers the SDK cached message container interface.
func Inspect(msgs []sdk.Msg) ([]sdk.Msg, error) {
	if e := btc.ValidateCreditMessageOrder(msgs); e != nil { return nil,e }
	out := make([]sdk.Msg, 0)
	visited := 0
	var visit func(sdk.Msg, int) error
	visit = func(m sdk.Msg, depth int) error {
		visited++
		// These envelope safety caps exceed the SDK's normal Any decoding
		// depth/host byte budget. BTC material limits apply separately; do not
		// impose the 128 BTC-needs limit on ordinary governance messages.
		if depth > 64 || visited > 1<<20 {
			return errors.New("BTC wrapper inspection budget exceeded")
		}
		switch m.(type) {
		case *btc.MsgSubmitTxEvidence, *btc.MsgSubmitHeaders, *btc.MsgCreditDeposit:
			if depth != 0 {
				return errors.New("wrapped BTC messages unsupported")
			}
			out = append(out, m)
		}
		var nested []sdk.Msg
		var err error
		switch wrapper := m.(type) {
		case interface{ GetMessages() ([]sdk.Msg, error) }:
			nested, err = wrapper.GetMessages()
		case interface{ GetMsgs() ([]sdk.Msg, error) }:
			nested, err = wrapper.GetMsgs()
		case interface{ GetMessage() (sdk.Msg, error) }:
			var child sdk.Msg
			child, err = wrapper.GetMessage()
			if err == nil {
				nested = []sdk.Msg{child}
			}
		}
		if err != nil {
			return err
		}
		if len(nested) > 0 {
			for _, n := range nested {
				if err := visit(n, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, m := range msgs {
		if err := visit(m, 0); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func Resolve(ctx sdk.Context, decoder sdk.TxDecoder, resolver MaterialResolver, txs [][]byte) (admission.AcceptedView, []admission.Need, error) {
	var msgs []sdk.Msg
	for _, raw := range txs {
		tx, err := decoder(raw)
		// Existing proposal wrappers own injected non-SDK envelopes and must validate
		// them before Process reaches this adapter.
		if err != nil {
			continue
		}
		found, err := Inspect(tx.GetMsgs())
		if err != nil {
			return admission.AcceptedView{}, nil, err
		}
		if scoped,ok := resolver.(interface{ValidateCreditDependencyScope(sdk.Context,[]sdk.Msg)error}); ok {
			if e := scoped.ValidateCreditDependencyScope(ctx,found); e != nil { return admission.AcceptedView{},nil,e }
		}
		msgs = append(msgs, found...)
	}
	return resolver.ResolveAdmissionMaterial(ctx, msgs)
}

func WrapProcess(next sdk.ProcessProposalHandler, decoder sdk.TxDecoder, resolver MaterialResolver, runtime AdmissionRuntime) sdk.ProcessProposalHandler {
	return func(ctx sdk.Context, req *abci.RequestProcessProposal) (*abci.ResponseProcessProposal, error) {
		result, err := next(ctx, req)
		if err != nil || result.Status != abci.ResponseProcessProposal_ACCEPT {
			return result, err
		}
		view, needs, err := Resolve(ctx, decoder, resolver, req.Txs)
		if err != nil {
			return &abci.ResponseProcessProposal{Status: abci.ResponseProcessProposal_REJECT}, nil
		}
		if len(needs) == 0 {
			return result, nil
		}
		snapshot, life := runtime.LoadAdmissionSnapshot()
		reason := admission.Check(snapshot, life, view, needs, time.Now(), admission.DefaultPolicy())
		if reason != admission.Ready {
			ctx.Logger().Info("BTC_LOCAL_ADMISSION_REJECT", "reason", reason)
			return &abci.ResponseProcessProposal{Status: abci.ResponseProcessProposal_REJECT}, nil
		}
		return result, nil
	}
}

// WrapPrepare filters candidates before the existing pipeline fixes system
// ordering. Signed multi-message transactions are kept or deferred atomically.
func WrapPrepare(next sdk.PrepareProposalHandler, decoder sdk.TxDecoder, resolver MaterialResolver, runtime AdmissionRuntime) sdk.PrepareProposalHandler {
	return func(ctx sdk.Context, req *abci.RequestPrepareProposal) (*abci.ResponsePrepareProposal, error) {
		copyReq := *req
		copyReq.Txs = make([][]byte, 0, len(req.Txs))
		var selected [][]byte
		for _, raw := range req.Txs {
			tx, err := decoder(raw)
			if err != nil {
				copyReq.Txs = append(copyReq.Txs, raw)
				continue
			}
			found, err := Inspect(tx.GetMsgs())
			if err != nil {
				continue
			}
			if len(found) == 0 {
				copyReq.Txs = append(copyReq.Txs, raw)
				continue
			}
			candidate := append(append([][]byte(nil), selected...), raw)
			view, needs, err := Resolve(ctx, decoder, resolver, candidate)
			if err != nil {
				continue
			}
			snapshot, life := runtime.LoadAdmissionSnapshot()
			if admission.Check(snapshot, life, view, needs, time.Now(), admission.DefaultPolicy()) != admission.Ready {
				continue
			}
			selected = candidate
			copyReq.Txs = append(copyReq.Txs, raw)
		}
		return next(ctx, &copyReq)
	}
}
