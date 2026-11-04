# Embedded Bitcoin observation

`noderuntime` is an SDK-independent, single-process T01 lifecycle owner. It uses
the production P2P source, complete fixed registry snapshot loader and scanner.
It never spawns a process, holds keys, or issues assets. By default it does not
send transactions. D13 permits explicit pre-Start injection of an outbox SDK
transport; that account must be serialized and supplied by the host, never
discovered automatically. Header/proof submissions cannot mint assets.

D13 admission runs on the same serial Source worker. CheckTx may enqueue bounded
needs; proposal callbacks only load immutable snapshots. Source faults, accepted
view changes and shutdown invalidate snapshots. No local readiness enters SDK
execution or replay. Legacy coverage/health entries are archived without fake
acknowledgements, and the live worker stages only Header/TxEvidence messages.

The default is disabled: no query, dial, storage or worker. Explicitly enabling
one regtest observation requires the node's own numeric-loopback API, expected
chain ID, one or two numeric-loopback Bitcoin peers, a target height 0..4096 and
the bounded filesystem required by `neutrinobackend`. No RPC fallback exists.

`Start(nodeContext)` is idempotent. `Close` cancels and joins the real worker,
source and owned query pool. It must complete before closing the host's state.
Snapshots are value copies for diagnostics; they are not consensus state,
accepted Bitcoin headers, qualified coverage, credit receipts or balances.

The worker waits at most 120 seconds for a synchronized complete fixed registry
and header/filter readiness, then gives the entire scan at most 120 seconds.
Each source request remains limited to 30 seconds. Failure stops the observation;
there is no auto-restart or partial success. Source network/cache/history and
kernel filesystem budgets apply to the entire instance. A shared-process OOM
can still affect the node; this is not OS memory isolation for a Go package.

After one successful complete scan the source is closed before publishing
`observed`. Only an aggregate diagnostic summary is retained. There is no
durable checkpoint, continuous scheduler, outbox, recovery or issuance gate;
those remain subsequent tasks. A restart explicitly repeats the observation.

The host integration is `protocol/app`: API route registration starts the task;
node `Close` cancels/joins it before closing BaseApp. Consensus callbacks never
perform scanner or network I/O, and no Keeper/SDK Context crosses this boundary.
