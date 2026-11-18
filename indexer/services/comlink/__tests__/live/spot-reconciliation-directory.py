"""T04 test-only fixed-height node directory comparison; no database writes."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import time

POLICY = {"ASSET_POLICY_STATUS_UNSPECIFIED": "0", "ASSET_POLICY_STATUS_ACTIVE": "1", "ASSET_POLICY_STATUS_PAUSED": "2", "ASSET_POLICY_STATUS_RETIRED": "3"}
MARKET = {"STATUS_UNSPECIFIED": "0", "STATUS_ACTIVE": "1", "STATUS_PAUSED": "2", "STATUS_CANCEL_ONLY": "3", "STATUS_POST_ONLY": "4", "STATUS_INITIALIZING": "5", "STATUS_FINAL_SETTLEMENT": "6"}
FLAGS = ["deposits_enabled", "withdrawals_enabled", "spot_trading_enabled", "perpetual_enabled"]

def camel(key):
    a = key.split("_")
    return a[0] + "".join(x.title() for x in a[1:])

def field(row, key, default=None):
    return row.get(key, row.get(camel(key), default))

def policy(row):
    status = field(row, "status", "0")
    return {"asset_id": str(field(row, "asset_id", "0")), "status": POLICY.get(str(status), str(status)), **{f: field(row, f, False) for f in FLAGS}}

def market(row):
    meta = row.get("spot_clob_metadata", row)
    return {"id": str(row.get("id", row.get("clobPairId", "0"))), "base": str(field(meta, "base_asset_id", "0")), "quote": str(field(meta, "quote_asset_id", "0")), "step": str(field(row, "step_base_quantums", "0")), "tick": str(field(row, "subticks_per_tick", "0")), "exponent": str(field(row, "quantum_conversion_exponent", "0")), "status": MARKET.get(str(row.get("status", "0")), str(row.get("status", "0")))}

def compare(genesis_bytes, material, catalog, node_market):
    genesis = json.loads(genesis_bytes)
    assert genesis["chain_id"] == material["runId"] == catalog["sync"]["chainId"], "directory chain"
    assert str(catalog["sync"]["projectedHeight"]) == material["height"], "directory height"
    boot = catalog["data"]["genesis"]
    assert boot["available"] and boot["sha256"] == hashlib.sha256(genesis_bytes).hexdigest(), "directory genesis digest"
    expected = {p["asset_id"]: p for p in map(policy, genesis["app_state"]["assets"]["asset_policies"])}
    for p in map(policy, catalog["data"]["eventPolicies"]):
        expected[p["asset_id"]] = p
    actual_list = list(map(policy, material["policies"]["policies"]))
    actual = {p["asset_id"]: p for p in actual_list}
    assert len(actual) == len(actual_list), "duplicate policy"
    assert expected == actual, "fixed-height policies differ"
    markets = [m for m in genesis["app_state"]["clob"]["clob_pairs"] if str(m["id"]) == "100"]
    assert len(markets) == 1, "fixture market absent"
    expected_market = market(markets[0])
    for m in catalog["data"]["eventMarkets"]:
        if str(m["clobPairId"]) == "100":
            expected_market = market(m)
    assert expected_market == market(node_market["clob_pair"]), "fixed-height market differs"
    return {"status": "PASS", "height": material["height"], "policyCount": str(len(actual)), "market": expected_market, "genesisSha256": boot["sha256"]}

def main():
    p = argparse.ArgumentParser(); p.add_argument("--config"); p.add_argument("--stdin", action="store_true"); a = p.parse_args()
    if a.stdin:
        data = json.load(sys.stdin)
        result = compare(data["genesis"].encode(), data["material"], data["catalog"], data["material"]["market"])
        print(json.dumps(result)); return
    if not a.config:
        p.error("--config or --stdin required")
    cfg = json.loads(Path(a.config).read_text()); root = Path(cfg["evidence"]); seen = set(); end = time.monotonic() + 7500
    while time.monotonic() < end:
        for cp in sorted((root / "checkpoints").glob("*")):
            if cp.name in seen or not (cp / "fixed-watermark.json.txt").exists():
                continue
            m = json.loads((cp / "node-material.json.txt").read_text())
            cmd = [cfg["node"], "query", "clob", "show-clob-pair", "100", "--height", m["height"], "--node", cfg["rpc"], "-o", "json"]
            # Offline ledger export deliberately restarts node0. Retry transport only,
            # without substituting another height or accepting missing directory data.
            until = time.monotonic() + 120
            while True:
                try:
                    r = subprocess.run(cmd, capture_output=True, timeout=5)
                    if r.returncode == 0:
                        break
                    error = r.stderr.decode()
                    if not any(x in error for x in ["connection refused", "connection reset", "EOF", "context deadline exceeded"]):
                        raise AssertionError("fixed-height market CLI failed: " + error[:200])
                except subprocess.TimeoutExpired:
                    error = "CLI transport timeout"
                if time.monotonic() >= until:
                    raise TimeoutError("fixed-height market retry deadline: " + error[:200])
                time.sleep(1)
            (cp / "node-market.json.txt").write_bytes(r.stdout)
            result = compare((root / "actual-genesis.json.txt").read_bytes(), m, json.loads((cp / "catalog.json.txt").read_text()), json.loads(r.stdout))
            result["command"] = cmd; result["exit"] = r.returncode
            (cp / "directory-comparison.json.txt").write_text(json.dumps(result, indent=2))
            seen.add(cp.name); print("DIRECTORY_PASS", cp.name, m["height"], flush=True)
        if len(seen) == 12:
            print("EXIT=0 checkpoints=12", flush=True); return
        if "EXIT=1" in Path(cfg["liveLog"]).read_text():
            raise RuntimeError("live fixture failed before directory completion")
        time.sleep(2)
    raise TimeoutError("directory capture deadline")

if __name__ == "__main__":
    main()
