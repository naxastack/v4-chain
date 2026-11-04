package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	reg "naxa.local/tssnetworkvalidation/internal/bitcoinregtest"
)

type NetworkRegtestOptions struct {
	StateParent, CoreBin string
	RPCPort              int
	AllowRegtest         bool
}
type NetworkPayment struct {
	Scenario, Kind string
	Stage          int
	Epoch          uint64
	Required       uint16
	Signers        []uint16
	Path           []uint32
	Session        [32]byte
	WorkerPIDs     []int
	Workers        []worker.SigningSummary
	Receipt        reg.Receipt
}
type NetworkRegtestReport struct {
	Status, Network, StateRoot, RunID          string
	Source                                     BuildSource
	CoreVersion, CorePID, CoreExit             int
	CoreStopped                                bool
	MaxCoreBytes                               int64
	Maintenance                                []MaintenanceReport `json:"-"`
	Payments                                   []NetworkPayment    `json:"-"`
	Calls                                      []reg.CallRecord    `json:"-"`
	MaintenanceFiles, PaymentFiles, TraceFiles []string
	PaymentCount, RPCCalls                     int
	Limitations                                []string
}

var networkRegtestScenarios = []string{"two-refreshes", "refresh3", "refresh4", "replace", "all-new", "grow-shrink", "threshold-grow-shrink", "threshold-same"}

func RunNetworkRegtest(ctx context.Context, binary string, o NetworkRegtestOptions) (NetworkRegtestReport, error) {
	return runNetworkRegtest(ctx, binary, o, networkRegtestScenarios)
}

func runNetworkRegtest(ctx context.Context, binary string, o NetworkRegtestOptions, scenarios []string) (report NetworkRegtestReport, retErr error) {
	if !o.AllowRegtest || o.StateParent == "" {
		return report, tss.ErrConfig
	}
	if e := ctx.Err(); e != nil {
		return report, e
	}
	parent, e := store.OpenHome(o.StateParent, false)
	if e != nil {
		return report, e
	}
	if e = parent.Close(); e != nil {
		return report, e
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	root, e := os.MkdirTemp(o.StateParent, "tss-network-regtest-")
	if e != nil {
		return report, e
	}
	report.StateRoot = root
	report.Network = "regtest"
	report.Status = "failed"
	report.Source, e = source(binary)
	if e != nil {
		return report, e
	}
	report.Limitations = []string{"Isolated regtest only; no NAXA SignPermit or production custody.", "Old sufficient shares, side-channel and complete-home rollback risks remain deferred.", "Dependency licensing requires the pre-release audit; technical results do not authorize release."}
	coreDir, e := os.MkdirTemp(root, "core-")
	if e != nil {
		return report, e
	}
	core, e := reg.StartOwnedCore(ctx, reg.Options{StateDir: coreDir, CoreBin: o.CoreBin, RPCPort: o.RPCPort})
	if e != nil {
		return report, e
	}
	report.CorePID = core.PID()
	report.RunID = core.RunID()
	client := core.Client()
	var traceErr error
	storedPayments := 0
	flushPayments := func() error {
		if len(report.Payments) == storedPayments {
			return nil
		}
		name := filepath.Join(root, fmt.Sprintf("payments-%03d.json", len(report.PaymentFiles)))
		raw, e := json.Marshal(report.Payments[storedPayments:])
		if e != nil {
			return e
		}
		if e = store.WritePublicExclusive(name, raw); e != nil {
			return e
		}
		report.PaymentFiles = append(report.PaymentFiles, name)
		storedPayments = len(report.Payments)
		return nil
	}
	flushTrace := func() error {
		if len(report.Calls) == 0 {
			return nil
		}
		name := filepath.Join(root, fmt.Sprintf("rpc-%04d.json", len(report.TraceFiles)))
		raw, e := json.Marshal(report.Calls)
		if e != nil {
			return e
		}
		if e = store.WritePublicExclusive(name, raw); e != nil {
			return e
		}
		report.TraceFiles = append(report.TraceFiles, name)
		report.Calls = nil
		return nil
	}
	client.Trace = func(r reg.CallRecord) {
		if traceErr != nil {
			return
		}
		report.RPCCalls++
		if report.RPCCalls > 20000 {
			traceErr = tss.ErrResource
			return
		}
		report.Calls = append(report.Calls, r)
		if len(report.Calls) == 200 {
			traceErr = flushTrace()
		}
	}
	c := &reg.BudgetRPC{Client: client}
	c.Check = func() error { return traceErr }
	defer func() {
		closeErr := core.Close()
		retErr = errors.Join(retErr, closeErr)
		report.CoreExit = core.ExitCode()
		report.CoreStopped = closeErr == nil && report.CoreExit == 0
		report.MaxCoreBytes = c.MaxBytes
		if ctx.Err() != nil {
			retErr = errors.Join(retErr, ctx.Err())
		}
		retErr = errors.Join(retErr, traceErr, flushTrace(), flushPayments())
		if retErr != nil || !report.CoreStopped {
			report.Status = "failed"
			if retErr == nil {
				retErr = tss.ErrIO
			}
		} else {
			report.Status = "completed"
		}
	}()
	var network struct{ Version int }
	if e = c.Call(ctx, "getnetworkinfo", nil, &network); e != nil {
		return report, e
	}
	report.CoreVersion = network.Version
	if network.Version != 280100 {
		return report, reg.ErrRegtestConfig
	}
	var result json.RawMessage
	if e = c.Call(ctx, "createwallet", []string{"funding"}, &result); e != nil {
		return report, e
	}
	c.Client.Wallet = "funding"
	var miner string
	if e = c.Call(ctx, "getnewaddress", []string{"", "bech32m"}, &miner); e != nil {
		return report, e
	}
	if e = reg.Mine(ctx, c, miner, 101); e != nil {
		return report, e
	}
	recipientScript, e := reg.Script(miner)
	if e != nil {
		return report, e
	}
	seen := map[string]bool{}
	for _, scenario := range scenarios {
		startPayments := len(report.Payments)
		var old []reg.Funding
		var initial bitcoin.PublicRoot
		hooks := &maintenanceHooks{}
		hooks.Before = func(ctx context.Context, p *Plan, h maintenance.History, stage int) error {
			if scenario == "two-refreshes" && stage == 1 {
				return nil
			}
			current, e := h.Current()
			if e != nil {
				return e
			}
			nextRoot := bitcoin.PublicRoot{Point: current.RootPoint, ChainCode: current.ChainCode}
			if initial == (bitcoin.PublicRoot{}) {
				initial = nextRoot
			} else if initial != nextRoot {
				return tss.ErrConflict
			}
			old = nil
			for index := uint32(0); index < 10; index++ {
				plan, e := bitcoin.DerivePath(initial, []uint32{0, index})
				if e != nil {
					return e
				}
				out, e := bitcoin.BuildOutput(plan)
				if e != nil {
					return e
				}
				funding, e := reg.FundAddress(ctx, c, miner, out.Address)
				if e != nil {
					return e
				}
				old = append(old, funding)
			}
			return nil
		}
		hooks.After = func(ctx context.Context, p *Plan, h maintenance.History, stage int, _ *MaintenanceSessionReport) error {
			if scenario == "two-refreshes" && stage == 0 {
				return nil
			}
			current, e := h.Current()
			if e != nil {
				return e
			}
			if initial != (bitcoin.PublicRoot{Point: current.RootPoint, ChainCode: current.ChainCode}) || len(old) != 10 {
				return tss.ErrConflict
			}
			for index := uint32(0); index < 10; index++ {
				path := []uint32{0, index}
				plan, e := bitcoin.DerivePath(initial, path)
				if e != nil {
					return e
				}
				out, e := bitcoin.BuildOutput(plan)
				if e != nil {
					return e
				}
				if old[index].Address != out.Address {
					return tss.ErrConflict
				}
				fresh, e := reg.FundAddress(ctx, c, miner, out.Address)
				if e != nil {
					return e
				}
				for kind, funding := range []reg.Funding{old[index], fresh} {
					key := funding.UTXO.Outpoint.String()
					if seen[key] {
						return tss.ErrReplay
					}
					seen[key] = true
					payment, e := bitcoin.BuildPayment(funding.UTXO, recipientScript, out.Script, 50000, 2000)
					if e != nil {
						return e
					}
					signed, e := SignPaymentWithWorkers(ctx, binary, p, h, path, payment, int(index))
					if e != nil {
						return e
					}
					receipt, e := reg.PayAndVerify(ctx, c, miner, funding, payment, signed.Workers[0].Signature)
					if e != nil {
						return e
					}
					entry := NetworkPayment{Scenario: scenario, Kind: []string{"old-utxo", "new-utxo"}[kind], Stage: stage, Epoch: current.Epoch, Required: current.Required, Signers: append([]uint16(nil), signed.Manifest.Signers...), Path: path, Session: signed.Manifest.SessionID, Receipt: receipt}
					for _, worker := range signed.Workers {
						entry.WorkerPIDs = append(entry.WorkerPIDs, worker.Resources.PID)
					}
					entry.Workers = signed.Workers
					report.Payments = append(report.Payments, entry)
					report.PaymentCount = len(report.Payments)
					if report.PaymentCount%20 == 0 {
						if e = flushPayments(); e != nil {
							return e
						}
					}
				}
			}
			return nil
		}
		maintained, e := runMaintenanceValidation(ctx, binary, root, scenario, hooks)
		if e != nil {
			return report, fmt.Errorf("%w: regtest scenario %s", e, scenario)
		}
		expected := 20 * len(maintained.Sessions)
		if scenario == "two-refreshes" {
			expected = 20
		}
		if len(report.Payments)-startPayments != expected {
			return report, tss.ErrProtocol
		}
		report.Maintenance = append(report.Maintenance, maintained)
		name := filepath.Join(root, fmt.Sprintf("maintenance-%02d.json", len(report.MaintenanceFiles)))
		raw, e := json.Marshal(maintained)
		if e != nil {
			return report, e
		}
		if e = store.WritePublicExclusive(name, raw); e != nil {
			return report, e
		}
		report.MaintenanceFiles = append(report.MaintenanceFiles, name)
	}
	// Reports contain only public chain material and bounded RPC metadata.
	encoded, e := json.Marshal(report)
	if e != nil || len(encoded) > 1<<20 {
		return report, tss.ErrResource
	}
	return report, nil
}
