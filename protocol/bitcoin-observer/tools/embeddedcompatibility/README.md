# Embedded source verification tools

`check-node-runtime.sh --preflight-only` checks root free space only, before
creating build artifacts or starting services. Both this wrapper and the direct
node fixture require at least 15 GiB free to enter; refusal exits 78 in the
wrapper and is not an acceptance pass. Fixture waiting loops check the 10 GiB
runtime floor at most once per second. These checks do not enforce a filesystem
quota or monitor an entire Go build. No cleanup is performed automatically.
The original single-block fixture covers T01 lifecycle behavior. The continuous
fixture below adds T02 subsets, not the full T02 acceptance matrix. Small
package tests do not replace real node evidence.

`TestLiveNodeContinuousHeadersAndRestart` now shares the isolated Core/genesis
setup with the original single-block test. It uses height=-1, explicit public
account ownership and real fee-funded test accounts. It checks two rounds of
P2P/raw history and committed header advancement, observer-disabled registration
catchup, a heavier Core fork aligned through actual naxa header transactions,
same-home restart and SIGKILL recovery. Queue and facts are audited only after
the observer DB owner has stopped. There is no default node signer or minting.
The test-only SDKTransport may recover already-committed header receipts by
querying the real chain with no Broadcast callback; this is not a claim that
the node has automatic proof signing or that proof-send response loss passed.

Set optional `NAXA_NODE_ARTIFACT_DIR` to an absolute, test-owned evidence
directory to retain full continuous node logs before temporary homes are
removed. Each log is exclusively created with a unique name; no existing
artifact is overwritten. Stdout contains a bounded BTC-state tail. Never store
test key files or mnemonics in the evidence directory. The quota tmpfs persists
across these process restarts, not across host reboot. Multi-validator voting,
physical persistent-volume power loss and full deposit issuance remain separate
acceptance work; passing this fixture alone does not accept all of D12/D14/D15.

The real backend and its unit/live tests now live in
`../../p2psource/neutrinobackend`. This directory contains validation tooling,
not a node deployment program. Production packages must never import tools.

- `check-node-graph.sh`: overlay the actual protocol replacements in temporary
  modfiles, assert the selected library is the owned v4-chain copy, run affected
  source/Bitcoin-core tests, build dydxprotocold and an explicit-file link probe.
  It starts no node. Set GOTOOLCHAIN=go1.26.9; configure external fixtures only
  for actual live tests. Missing fixtures/SKIP do not count as live acceptance.
- `node_link_probe.go`: build-tag-ignore program, built explicitly by the script
  only. It links app and real backend, prints their types and exits. It starts
  no service and is never a deployment requirement.
- `check-node-runtime.sh`: real C acceptance, not a link probe. Builds the
  actual node from protocol's module graph, records binary hash/build metadata,
  runs single-PID observation, disabled and zero-peer cancellation fixtures,
  then selected app regressions. Requires explicit isolated Core/quota inputs;
  it is never a node deployment launcher and contains no real-funds workflow.
- `check-security.sh`: run a fixed GOVULNCHECK_BIN against the actual production
  source packages. Parse symbolic findings, not just JSON scanner exit status.
  The report path is explicit and failures are not suppressed.
- `summarize-vulns.jq`: distinguish called-symbol findings from the public OSV
  advisory catalog. Advisory metadata alone is not a finding.
- `compatibility_test.go`: library import/compile probe only, not node/runtime
  acceptance. Separate go.mod files do not isolate a final binary's MVS graph.

Public source version is v0.17.1 with the controlled adaptation under v4-chain;
see `../../third_party/neutrino/UPSTREAM.md` and both source manifests. Never use
the downloaded `naxastack/neutrino` reference checkout as a dependency, including
tests or link probes. Historical v0.16.2 rejection logs remain in develop/D12;
their old diagnostic-pass convention is not the current strict FD test.

The backend README contains current independent test commands. Stage execution,
actual commands/results, build timeouts and acceptance boundaries are recorded
under naxa-docs/develop/D12. Same-binary linking is not node lifecycle binding.
