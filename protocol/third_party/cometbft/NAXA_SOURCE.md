# Controlled CometBFT snapshot

Source: https://github.com/dydxprotocol/cometbft
Version: v0.38.6-0.20260428184537-904204b11c9e
Commit: 904204b11c9e
Upstream module identity: github.com/cometbft/cometbft

Copied from the already downloaded public Go module, not a local reference
repository. NAXA_UPSTREAM_SHA256.json records every original file SHA256.
Upstream LICENSE and NOTICE remain intact. No module cache files are edited.

The controlled patch only joins consensus reactor workers before shutdown can
close the block store. It adds an independent cancellation signal because the
pinned BaseService closes Quit only after OnStop returns. Admission tests are in
consensus/naxa_shutdown_test.go. No consensus messages, vote rules, state-machine
transitions or cryptographic algorithms are changed. The source snapshot keeps
the same Go minimum and dependencies; protocol/go.mod selects it explicitly.

Changes against the original file manifest must remain limited and reviewed.
Review upstream fixes before future dependency upgrades. This snapshot does not
replace the project's deferred release-wide license and security review.
