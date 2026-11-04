# bitcoin-p2p-source (in-process package)

The component synchronizes Bitcoin headers and downloads complete blocks through
an admitted backend. It provides read-only data to the scanner; it does not match
addresses, issue assets, sign, or manage keys. A deployed naxa node must run only
one resident `dydxprotocold` process. There is no subprocess, IPC, cgroup, private
tmpfs, or systemd prerequisite for this package.

Delivery includes the typed lifecycle boundary, bounded in-memory history and
the explicit `neutrinobackend` implementation. The latter uses the controlled
public-v0.17.1 adaptation in this checkout, never the local reference repository.
`New` still requires an explicit backend; there is no default successful stub.
Port tests use labelled fakes; backend tests separately use real Neutrino/Core.
Neither alone proves node lifecycle binding. That integration is owned by
`noderuntime` and `protocol/app`; its real-node checks are separate from port tests.

Each read must honor context cancellation. Close cancels and waits for backend
and active requests. A detached timeout goroutine, killing a helper or restarting
the node is not an acceptable implementation. The node must own component
creation, status, Close and shutdown ordering. Fatal Go OOM/panic can affect the
whole shared process; package boundaries are not OS fault isolation.

Reads are single-flight with an explicit busy error and bounded complete-block
decoding. History is limited to 4096 heights and 65536 positions, fails on
missing/ambiguous positions or reorg, and is not T02 persistence. Backend cache,
queue, disk accounting and real network bounds are exercised by the separate
backend admission tests, not inferred from these port tests.

Neutrino 46b0845/v0.18 uses different Go/btcd APIs from protocol. The selected
regtest backend uses v0.17.1 with a reviewed local adaptation in v4-chain;
see its README and third_party/neutrino/UPSTREAM.md. Separate modules and byte
interfaces do not isolate MVS. Final graph/build checks use protocol's actual
replacements; node configuration and lifecycle acceptance remain separate.
Historical process tests remain under `tools/supervisedp2pvalidation`, and are
reference evidence only, not acceptance of this architecture.
