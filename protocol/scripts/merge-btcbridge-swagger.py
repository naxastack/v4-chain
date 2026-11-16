"""Merge generated BTC paths/definitions while preserving existing YAML bytes."""
import json
import re
import sys
from pathlib import Path
import yaml

target, incoming = map(Path, sys.argv[1:])
text = target.read_text()
old = yaml.safe_load(text)
new = json.loads(incoming.read_text())
# Only our generated namespace is replaceable. Keep every other schema byte
# and model, and fail rather than overwriting unrelated conflicts.
for section, prefixes in (("paths", ("/naxa/btcbridge/v1/", "/naxa/btcbridge/v2/")), ("definitions", ("dydxprotocol.btcbridge.", "dydxprotocol.btcregistry."))):
    for key in list(old.get(section, {})):
        if not key.startswith(prefixes):
            continue
        match = re.search(r"^  " + re.escape(key) + r":\s*$", text, re.MULTILINE)
        if match is None:
            raise SystemExit(f"cannot locate owned generated block: {key}")
        following = re.search(r"^(?:\S|  \S)", text[match.end():], re.MULTILINE)
        end = match.end() + following.start() if following else len(text)
        text = text[:match.start()] + text[end:]
        del old[section][key]
pieces = {}
shared = {"google.protobuf.Any", "google.rpc.Status", "grpc.gateway.runtime.Error"}
for section in ("paths", "definitions"):
    additions = {}
    for key, value in new.get(section, {}).items():
        previous = old.get(section, {}).get(key)
        if previous is not None:
            if previous != value:
                if section == "definitions" and key in shared:
                    print(f"reusing existing project-wide Swagger model: {key}")
                    continue
                raise SystemExit(f"swagger conflict: {section}/{key}")
        else:
            additions[key] = value
    if additions:
        pieces[section] = "\n".join("  " + line if line else "" for line in yaml.safe_dump(additions, sort_keys=False).rstrip().splitlines()) + "\n"
for section in ("definitions", "paths"):
    if section not in pieces:
        continue
    start = re.search(rf"^{section}:\s*$", text, re.MULTILINE)
    if start is None:
        text += f"\n{section}:\n" + pieces[section]
        continue
    following = re.search(r"^[A-Za-z_][A-Za-z0-9_]*:", text[start.end():], re.MULTILINE)
    end = start.end() + following.start() if following else len(text)
    text = text[:end].rstrip() + "\n" + pieces[section] + text[end:]
merged = yaml.safe_load(text)
for section in ("paths", "definitions"):
    for key, value in old.get(section, {}).items():
        if merged[section][key] != value:
            raise SystemExit("existing Swagger content changed")
    for key, value in new.get(section, {}).items():
        if section == "definitions" and key in shared and key in old.get(section, {}):
            continue
        if merged[section][key] != value:
            raise SystemExit("missing generated Swagger content")
target.write_text(text)
print("preserved existing Swagger; merged generated BTC paths and definitions")
