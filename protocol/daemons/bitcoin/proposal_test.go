package bitcoin

import (
	"cosmossdk.io/log"
	"errors"
	abci "github.com/cometbft/cometbft/abci/types"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	gov "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	delay "github.com/dydxprotocol/v4-chain/protocol/x/delaymsg/types"
	"google.golang.org/protobuf/proto"
	"testing"
	"time"
)

type testTx struct{ msgs []sdk.Msg }

func (tx testTx) GetMsgs() []sdk.Msg                  { return tx.msgs }
func (tx testTx) GetMsgsV2() ([]proto.Message, error) { return nil, nil }

type resolverStub struct {
	calls int
	err   error
}

func (r *resolverStub) ResolveAdmissionMaterial(_ sdk.Context, msgs []sdk.Msg) (admission.AcceptedView, []admission.Need, error) {
	r.calls++
	if r.err != nil {
		return admission.AcceptedView{}, nil, r.err
	}
	var needs []admission.Need
	for _, m := range msgs {
		if _, ok := m.(*btc.MsgSubmitTxEvidence); ok {
			needs = append(needs, admission.Need{Size: 10})
		}
	}
	return admission.AcceptedView{}, needs, nil
}

type runtimeStub struct {
	s     *admission.Snapshot
	life  admission.Lifecycle
	loads int
}

type scopedResolverStub struct {
	resolverStub
	scopeCalls int
}

func (r *scopedResolverStub) ValidateCreditDependencyScope(_ sdk.Context, msgs []sdk.Msg) error {
	r.scopeCalls++
	proof := false
	for _, msg := range msgs {
		switch msg.(type) {
		case *btc.MsgSubmitTxEvidence:
			proof = true
		case *btc.MsgCreditDeposit:
			if !proof {
				return errors.New("proof outside this SDK transaction")
			}
		}
	}
	return nil
}

func TestResolvePreservesSDKDependencyScope(t *testing.T) {
	decode := func(raw []byte) (sdk.Tx, error) {
		switch raw[0] {
		case 1:
			return testTx{[]sdk.Msg{&btc.MsgSubmitTxEvidence{}}}, nil
		case 2:
			return testTx{[]sdk.Msg{&btc.MsgCreditDeposit{}}}, nil
		default:
			return testTx{[]sdk.Msg{&btc.MsgSubmitTxEvidence{}, &btc.MsgCreditDeposit{}}}, nil
		}
	}
	r := &scopedResolverStub{}
	if _, _, e := Resolve(sdk.Context{}, decode, r, [][]byte{{1}, {2}}); e == nil || r.scopeCalls != 2 {
		t.Fatal("separate SDK transactions were flattened", e, r.scopeCalls)
	}
	r = &scopedResolverStub{}
	if _, _, e := Resolve(sdk.Context{}, decode, r, [][]byte{{3}}); e != nil || r.scopeCalls != 1 {
		t.Fatal("combined SDK transaction rejected", e, r.scopeCalls)
	}
}

func (r *runtimeStub) LoadAdmissionSnapshot() (*admission.Snapshot, admission.Lifecycle) {
	r.loads++
	return r.s, r.life
}
func (r *runtimeStub) WarmAdmission(admission.AcceptedView, []admission.Need) error {
	panic("consensus must not warm")
}
func decoderStub(raw []byte) (sdk.Tx, error) {
	if len(raw) == 0 {
		return nil, errors.New("injected")
	}
	if raw[0] == 1 {
		return testTx{[]sdk.Msg{&btc.MsgSubmitTxEvidence{}}}, nil
	}
	return testTx{}, nil
}

func TestProposalAdmissionReadOnlyAndOrdinaryProgress(t *testing.T) {
	resolve := &resolverStub{}
	runtime := &runtimeStub{}
	next := func(sdk.Context, *abci.RequestProcessProposal) (*abci.ResponseProcessProposal, error) {
		return &abci.ResponseProcessProposal{Status: abci.ResponseProcessProposal_ACCEPT}, nil
	}
	handler := WrapProcess(next, decoderStub, resolve, runtime)
	ctx := sdk.Context{}
	// A failed local check is logged; install the SDK no-op logger.
	ctx = ctx.WithLogger(log.NewNopLogger())
	got, err := handler(ctx, &abci.RequestProcessProposal{Txs: [][]byte{{2}}})
	if err != nil || got.Status != abci.ResponseProcessProposal_ACCEPT || runtime.loads != 0 {
		t.Fatal("ordinary proposal gated")
	}
	got, err = handler(ctx, &abci.RequestProcessProposal{Txs: [][]byte{{1}}})
	if err != nil || got.Status != abci.ResponseProcessProposal_REJECT {
		t.Fatal("missing local material accepted")
	}
	runtime.life = admission.Lifecycle{Enabled: true, Running: true, Generation: 1}
	runtime.s, _ = admission.NewSnapshot(1, 1, admission.AcceptedView{}, time.Now(), []admission.Binding{{Need: admission.Need{Size: 10}, TxCount: 1}})
	got, err = handler(ctx, &abci.RequestProcessProposal{Txs: [][]byte{{1}}})
	if err != nil || got.Status != abci.ResponseProcessProposal_ACCEPT {
		t.Fatal("ready proposal rejected")
	}
	prepare := WrapPrepare(func(_ sdk.Context, req *abci.RequestPrepareProposal) (*abci.ResponsePrepareProposal, error) {
		return &abci.ResponsePrepareProposal{Txs: req.Txs}, nil
	}, decoderStub, resolve, &runtimeStub{})
	out, err := prepare(ctx, &abci.RequestPrepareProposal{Txs: [][]byte{{}, {1}, {2}}})
	if err != nil || len(out.Txs) != 2 || len(out.Txs[0]) != 0 {
		t.Fatal("ordinary/injected envelope ordering changed")
	}
}
func TestRejectWrappedBTC(t *testing.T) {
	wrapper := authz.NewMsgExec(sdk.AccAddress(make([]byte, 20)), []sdk.Msg{&btc.MsgSubmitTxEvidence{}})
	if _, err := Inspect([]sdk.Msg{&wrapper}); err == nil {
		t.Fatal("wrapped BTC bypass")
	}
	any, err := codectypes.NewAnyWithValue(&btc.MsgSubmitTxEvidence{})
	if err != nil {
		t.Fatal(err)
	}
	for _, msg := range []sdk.Msg{&gov.MsgSubmitProposal{Messages: []*codectypes.Any{any}}, &delay.MsgDelayMessage{Msg: any}} {
		if _, err := Inspect([]sdk.Msg{msg}); err == nil {
			t.Fatal("governance/delay wrapper bypass")
		}
	}
}

func TestOrdinaryContainersDoNotInheritBTCNeedLimit(t *testing.T) {
	item, err := codectypes.NewAnyWithValue(&authz.MsgGrant{})
	if err != nil {
		t.Fatal(err)
	}
	proposal := &gov.MsgSubmitProposal{Messages: make([]*codectypes.Any, 200)}
	for i := range proposal.Messages {
		proposal.Messages[i] = item
	}
	if found, err := Inspect([]sdk.Msg{proposal}); err != nil || len(found) != 0 {
		t.Fatal("BTC budget changed ordinary container inspection", err)
	}
}
