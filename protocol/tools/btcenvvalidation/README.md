# D10 isolated environment validation

These scripts prepare and verify test inputs, not a Bitcoin bridge. They do not
register addresses, certify coverage, mint tokens, or implement TSS/redemption.
THORNode and Babylon remain read-only references. No global Go/GPG configuration
or system Bitcoin installation is required.

The fixed runtime root is `/home/peter/naxa-btc-scan-regtest-1`. Test secrets stay
there, never in this repository or execution logs. All services bind loopback.
Bitcoin Core 28.1 is pinned solely for trusted isolated regtest fixtures, not a
current supported production recommendation. Public P2P, discovery, UPnP and
automatic outbound connections are disabled. Review current advisories before
changing that boundary or selecting production software.

## Tools

- `license-inventory.sh NEW_ABSOLUTE_LOG_DIR`: snapshot actual imported module
  notices and hashes for the three D10 modules; not a legal/security audit.
- `core-verify.sh [verify-only]`: check the pinned signer, archive digest and
  versions. An initial install refuses to overwrite an existing installation.
  GPG may return 2 for unknown other signers; the gate independently requires the
  exact accepted `VALIDSIG` fingerprint and refuses bad/revoked/expired signatures.
- `environment.sh`: initialize/start/stop Core and naxa test fixtures. Initial
  creation refuses existing directories. `naxa-resume` only resumes a completed
  pre-start base-genesis checkpoint; it refuses existing chain databases.
  Shutdown validates each saved PID's executable and home, never uses broad pkill.
- `check-naxa.sh TAG MINIMUM_HEIGHT`: verify four voting powers, chain ID, common
  committed block and finite consensus limits against real RPC responses.
- `restart-check.sh`: stop/restart the same initialized naxa instance and verify
  old block identity, unchanged genesis, continued progress and zero BTC supply.
- `resource-check.sh`: sample free space, runtime and log budgets. This is not a
  continuous monitor. The smoke-test operator must invoke it between steps.
- `logrotate.conf`: scoped 64 MiB rotations below the 100 MiB per-file ceiling;
  two rotations for each of five live logs. Validate with user-owned state:

      /usr/sbin/logrotate --debug --state /home/peter/naxa-btc-scan-regtest-1/logrotate.status logrotate.conf

No recurring jobs are installed. Do not leave these smoke fixtures unattended;
future scanner deployment must enforce continuous resource/queue policy itself.
Copy fault evidence before rotating logs; copytruncate is not a lossless collector
under concurrent writes. It is not used to claim complete business audit logs.

## Resume the prepared instance

After checking free space, the frozen genesis/config hashes and port availability:

    bash environment.sh core-start
    bash environment.sh naxa-start
    bash check-naxa.sh manual-check 5

Do not run `naxa-init`, `naxa-resume` or `fork-test` to restore an already accepted
instance. `fork-test` mutates only the dedicated Core fixture to create branches
and is not a normal observer operation. It preserves existing branch A on retry;
different coinbase scripts prevent regenerating a previously invalidated block.
An instance with incorrect validator stake is refused rather than silently fixed.

After validation:

    bash environment.sh naxa-stop
    bash environment.sh core-stop

First initialization reuses the project's `protocol/testing/genesis.sh`; default
fixtures include synthetic quote/perpetual accounts. No BTC asset, supply or bridge
state is added. Four validators each self-delegate one native token for power 1.
Application genesis fields for BTC are future D11--D14 work.

Source binary build used the current unchanged production source with readonly
modules, `go build -p 2 -tags netgo`. Build provenance and runtime hashes are in
the D10 logs; untracked test preparation makes the Go VCS dirty flag true and is
not hidden. D10 completion does not authorize merging dev/main or real funds.
