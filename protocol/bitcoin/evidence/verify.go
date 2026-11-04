// Package evidence verifies transaction inclusion candidates. It does not
// authenticate unique positions, witnesses, scripts, UTXOs or asset issuance.
package evidence

import (
	"bytes"
	"errors"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

const MaxRawTxBytes = 100 << 10
const MaxMerkleDepth = 32

var (
	ErrConfig     = errors.New("invalid isolated evidence configuration")
	ErrProof      = errors.New("invalid transaction inclusion proof")
	ErrNotCurrent = errors.New("evidence header is not ready and canonical")
	ErrState      = errors.New("invalid durable evidence state")
	ErrConflict   = errors.New("conflicting transaction position or content")
	ErrBudget     = errors.New("evidence storage budget exceeded")
	ErrPrevout    = errors.New("referenced output is unavailable or not before spending position")
)

type Config struct {
	Genesis     chainhash.Hash
	RuleVersion uint32
}

func (c Config) Validate() error {
	if c.Genesis != *chaincfg.RegressionNetParams.GenesisHash || c.RuleVersion != 1 {
		return ErrConfig
	}
	return nil
}

type Ref struct {
	Genesis, BlockHash, TxID chainhash.Hash
	TxIndex                  uint32
}
type Position struct {
	BlockHash       chainhash.Hash
	Height, TxIndex uint32
}
type Request struct {
	Genesis, BlockHash   chainhash.Hash
	RuleVersion, TxIndex uint32
	RawTx                []byte
	Siblings             []chainhash.Hash
}

// HeaderReader must read authenticated D11 header state, never P2P claims.
type HeaderView struct {
	Hash, Parent, MerkleRoot chainhash.Hash
	Height                   uint32
	Canonical, Ready         bool
}
type HeaderReader interface {
	Lookup(chainhash.Hash) (HeaderView, error)
}

// AcceptedHeaderView is one stable authenticated host snapshot. Canonical flags
// and AcceptedTip MUST describe the same selected chain, never P2P state.
type AcceptedHeaderView interface {
	HeaderReader
	AcceptedTip() (HeaderView, error)
}

// VerifyInclusionAtView additionally enforces inclusion-counted confirmation
// depth. It still does not authenticate a unique transaction position or UTXO.
func VerifyInclusionAtView(req Request, view AcceptedHeaderView, cfg Config, depth uint32) (Candidate, error) {
	if view == nil || depth == 0 {
		return Candidate{}, ErrConfig
	}
	c, err := Verify(req, view, cfg)
	if err != nil {
		return Candidate{}, err
	}
	tip, err := view.AcceptedTip()
	if err != nil {
		return Candidate{}, err
	}
	if !tip.Canonical || !tip.Ready || tip.Height < c.head.Height ||
		uint64(tip.Height)-uint64(c.head.Height)+1 < uint64(depth) ||
		(tip.Height == c.head.Height && tip.Hash != c.head.Hash) {
		return Candidate{}, ErrNotCurrent
	}
	return c, nil
}

type Getter interface{ Get([]byte) ([]byte, error) }

// Candidate's fields are private so callers cannot mutate or fabricate a
// verified candidate. Getters return owned copies. Loaded audit records cannot
// be submitted to StoreCandidate without a fresh current Verify.
type Candidate struct {
	ref             Ref
	cfg             Config
	raw, nonWitness []byte
	siblings        []chainhash.Hash
	head            HeaderView
	currentVerified bool
}

func (c Candidate) Ref() Ref             { return c.ref }
func (c Candidate) Height() uint32       { return c.head.Height }
func (c Candidate) RawTx() []byte        { return bytes.Clone(c.raw) }
func (c Candidate) NonWitnessTx() []byte { return bytes.Clone(c.nonWitness) }

// Request returns owned audit bytes and path hashes. It grants no current
// authority and cannot mutate the stored candidate or promote a loaded record.
func (c Candidate) Request() Request {
	return Request{Genesis: c.cfg.Genesis, RuleVersion: c.cfg.RuleVersion, BlockHash: c.ref.BlockHash, TxIndex: c.ref.TxIndex,
		RawTx: bytes.Clone(c.raw), Siblings: append([]chainhash.Hash(nil), c.siblings...)}
}

func parse(raw []byte) (*wire.MsgTx, []byte, error) {
	if len(raw) == 0 || len(raw) > MaxRawTxBytes {
		return nil, nil, ErrProof
	}
	if e := checkCounts(raw); e != nil {
		return nil, nil, e
	}
	r := bytes.NewReader(raw)
	tx := new(wire.MsgTx)
	if e := tx.Deserialize(r); e != nil {
		return nil, nil, errors.Join(ErrProof, e)
	}
	if r.Len() != 0 {
		return nil, nil, ErrProof
	}
	if e := blockchain.CheckTransactionSanity(btcutil.NewTx(tx)); e != nil {
		return nil, nil, errors.Join(ErrProof, e)
	}
	var b bytes.Buffer
	if e := tx.SerializeNoWitness(&b); e != nil {
		return nil, nil, e
	}
	return tx, b.Bytes(), nil
}

// VerifyMerklePath reuses the D10 shape guards and btcd branch hash primitive.
// Odd-leaf aliases can both succeed; no unique-position claim is made here.
// The D10 comparison is documented against Summa's Apache-2.0 implementation;
// no reference checkout or external comparison implementation is imported.
func VerifyMerklePath(leaf chainhash.Hash, siblings []chainhash.Hash, index uint32, root chainhash.Hash) error {
	if len(siblings) > MaxMerkleDepth || (len(siblings) < 32 && uint64(index)>>uint(len(siblings)) != 0) {
		return ErrProof
	}
	current := leaf
	for _, sibling := range siblings {
		if index&1 == 0 {
			current = blockchain.HashMerkleBranches(&current, &sibling)
		} else {
			current = blockchain.HashMerkleBranches(&sibling, &current)
		}
		index >>= 1
	}
	if index != 0 || current != root {
		return ErrProof
	}
	return nil
}
func Verify(req Request, h HeaderReader, cfg Config) (Candidate, error) {
	return verify(req, h, cfg, true)
}
func verify(req Request, h HeaderReader, cfg Config, requireCurrent bool) (Candidate, error) {
	var c Candidate
	if e := cfg.Validate(); e != nil {
		return c, e
	}
	if h == nil || req.Genesis != cfg.Genesis || req.RuleVersion != cfg.RuleVersion {
		return c, ErrConfig
	}
	if len(req.Siblings) > MaxMerkleDepth || len(req.RawTx) > MaxRawTxBytes {
		return c, ErrProof
	}
	head, e := h.Lookup(req.BlockHash)
	if e != nil {
		return c, e
	}
	if head.Hash != req.BlockHash {
		return c, ErrProof
	}
	if requireCurrent && (!head.Ready || !head.Canonical) {
		return c, ErrNotCurrent
	}
	tx, body, e := parse(req.RawTx)
	if e != nil {
		return c, e
	}
	id := tx.TxHash()
	if e = VerifyMerklePath(id, req.Siblings, req.TxIndex, head.MerkleRoot); e != nil {
		return c, e
	}
	return Candidate{ref: Ref{cfg.Genesis, req.BlockHash, id, req.TxIndex}, cfg: cfg,
		raw: bytes.Clone(req.RawTx), nonWitness: body, siblings: append([]chainhash.Hash(nil), req.Siblings...), head: head, currentVerified: requireCurrent}, nil
}

type ParsedOutput struct {
	AmountSat int64
	Script    []byte
}

// ResolveOutput checks inclusion/currentness and order only. The caller still
// needs actual-position checks at proposal admission and deterministic business
// validation before using the candidate as a funding fact.
func ResolveOutput(r Getter, h HeaderReader, cfg Config, ref Ref, vout uint32, before Position) (ParsedOutput, error) {
	c, found, e := LoadCandidate(r, h, cfg, ref)
	if e != nil {
		return ParsedOutput{}, e
	}
	if !found {
		return ParsedOutput{}, ErrPrevout
	}
	head, e := h.Lookup(ref.BlockHash)
	if e != nil {
		return ParsedOutput{}, e
	}
	spend, e := h.Lookup(before.BlockHash)
	if e != nil {
		return ParsedOutput{}, e
	}
	if !head.Ready || !head.Canonical || !spend.Ready || !spend.Canonical || spend.Height != before.Height ||
		head.Height > before.Height || (head.Height == before.Height && (head.Hash != before.BlockHash || ref.TxIndex >= before.TxIndex)) {
		return ParsedOutput{}, ErrPrevout
	}
	tx, _, e := parse(c.nonWitness)
	if e != nil {
		return ParsedOutput{}, e
	}
	if uint64(vout) >= uint64(len(tx.TxOut)) {
		return ParsedOutput{}, ErrPrevout
	}
	out := tx.TxOut[vout]
	return ParsedOutput{AmountSat: out.Value, Script: bytes.Clone(out.PkScript)}, nil
}
