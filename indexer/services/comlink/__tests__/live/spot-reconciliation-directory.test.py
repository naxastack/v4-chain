"""Regression cases for the test-only T04 directory comparison."""
import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("directory", Path(__file__).with_name("spot-reconciliation-directory.py"))
d = importlib.util.module_from_spec(spec); spec.loader.exec_module(d)

class DirectoryTests(unittest.TestCase):
    def setUp(self):
        self.p = {"asset_id": 2, "status": "ASSET_POLICY_STATUS_ACTIVE", "deposits_enabled": True}
        self.market = {"id": 100, "spot_clob_metadata": {"base_asset_id": 2, "quote_asset_id": 0}, "step_base_quantums": "1000", "subticks_per_tick": 1, "quantum_conversion_exponent": 0, "status": "STATUS_ACTIVE"}
        self.raw = json.dumps({"chain_id": "unit-chain", "app_state": {"assets": {"asset_policies": [self.p]}, "clob": {"clob_pairs": [self.market]}}}).encode()
        self.material = {"runId": "unit-chain", "height": "9007199254740993", "policies": {"policies": [{**self.p, "status": 1}]}}
        self.catalog = {"sync": {"chainId": "unit-chain", "projectedHeight": "9007199254740993"}, "data": {"genesis": {"available": True, "sha256": hashlib.sha256(self.raw).hexdigest()}, "eventPolicies": [], "eventMarkets": []}}
    def run_comparison(self, market=None):
        return d.compare(self.raw, self.material, self.catalog, {"clob_pair": market or self.market})
    def test_exact_integer_height_and_valid_directory(self):
        self.assertEqual(self.run_comparison()["height"], "9007199254740993")
    def test_changed_policy_is_rejected(self):
        self.material["policies"]["policies"][0]["deposits_enabled"] = False
        with self.assertRaisesRegex(AssertionError, "policies differ"): self.run_comparison()
    def test_market_mismatch_is_rejected(self):
        market = copy.deepcopy(self.market); market["step_base_quantums"] = "1001"
        with self.assertRaisesRegex(AssertionError, "market differs"): self.run_comparison(market)
    def test_genesis_source_mismatch_is_rejected(self):
        self.catalog["data"]["genesis"]["sha256"] = "bad"
        with self.assertRaisesRegex(AssertionError, "genesis digest"): self.run_comparison()
    def test_real_event_overrides_genesis(self):
        self.catalog["data"]["eventPolicies"] = [{"assetId": "2", "status": "2", "depositsEnabled": False}]
        self.material["policies"]["policies"] = [{"asset_id": 2, "status": 2}]
        self.assertEqual(self.run_comparison()["status"], "PASS")

if __name__ == "__main__": unittest.main()
