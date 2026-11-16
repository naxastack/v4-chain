import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import yaml

class RegistrySwaggerMergeTest(unittest.TestCase):
    def test_replaces_owned_v2_but_preserves_other_modules(self):
        with tempfile.TemporaryDirectory() as directory:
            base = Path(directory)
            target = base / "swagger.yaml"
            incoming = base / "generated.json"
            target.write_text("""swagger: '2.0'
paths:
  /naxa/btcbridge/v2/registry-revisions:
    get: {operationId: oldRegistry}
  /other/v2/stable:
    get: {operationId: untouched} # keep custom comment
definitions:
  dydxprotocol.btcbridge.OldV2:
    type: object
  dydxprotocol.btcregistry.Old:
    type: object
  other.Stable:
    type: string
""")
            incoming.write_text(json.dumps({"paths": {"/naxa/btcbridge/v2/registry-revisions": {"get": {"operationId": "newRegistry"}}}, "definitions": {"dydxprotocol.btcregistry.Current": {"type": "object"}}}))
            result = subprocess.run([sys.executable, str(Path(__file__).with_name("merge-btcbridge-swagger.py")), str(target), str(incoming)], capture_output=True, text=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            text = target.read_text()
            merged = yaml.safe_load(text)
            self.assertIn("# keep custom comment", text)
            self.assertEqual(merged["paths"]["/other/v2/stable"]["get"]["operationId"], "untouched")
            self.assertNotIn("dydxprotocol.btcbridge.OldV2", merged["definitions"])
            self.assertNotIn("dydxprotocol.btcregistry.Old", merged["definitions"])
            self.assertIn("dydxprotocol.btcregistry.Current", merged["definitions"])

if __name__ == "__main__":
    unittest.main()
