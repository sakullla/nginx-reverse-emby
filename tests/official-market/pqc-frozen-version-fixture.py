"""Sign a test-only market projection that reuses the frozen DoH version."""

import base64
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import sys

provider, legacy_provenance, candidate, output = map(Path, sys.argv[1:])
output.mkdir()
for name in (".gitattributes", "AGENTS.md", "NOTICE", "SBOM.spdx.json", "THIRD_PARTY_LICENSES.json"):
    shutil.copyfile(candidate / name, output / name)
legacy = json.loads(legacy_provenance.read_bytes())
provenance = json.loads((candidate / "provenance.json").read_bytes())
market = (candidate / "market.yaml").read_text()
old_version = next(item["version"] for item in legacy["packages"] if item["id"] == "doh")
picked = next(item for item in provenance["packages"] if item["id"] == "doh")
new_version = picked["version"]
if old_version == new_version:
    raise RuntimeError("release reused the frozen DoH version")
old_url = picked["package_url"]
new_url = old_url.replace(f"/doh-{new_version}-", f"/doh-{old_version}-")
before, marker, after = market.partition('  - id: "doh"\n')
if not marker or not after.startswith(f'    version: "{new_version}"\n') or old_url not in after or new_url == old_url:
    raise RuntimeError("signed market DoH entry is not canonical")
market = before + marker + after.replace(f'    version: "{new_version}"\n', f'    version: "{old_version}"\n', 1).replace(old_url, new_url, 1)
market_bytes = market.encode()
(output / "market.yaml").write_bytes(market_bytes)
provenance["market_sha256"] = hashlib.sha256(market_bytes).hexdigest()
picked["version"] = old_version
picked["package_url"] = new_url
provenance_bytes = (json.dumps(provenance, indent=2, ensure_ascii=False) + "\n").encode()
(output / "provenance.json").write_bytes(provenance_bytes)
digest = hashlib.sha256(provenance_bytes)
request = json.dumps({"digest_sha256": base64.b64encode(digest.digest()).decode(),
                      "identity": provenance["signer_identity"], "purpose": "provenance"}).encode()
signature = json.loads(subprocess.check_output([provider, "sign"], input=request))
envelope = {"schema_version": 2, "algorithm": signature["algorithm"], "identity": signature["identity"],
            "purpose": signature["purpose"], "payload_sha256": digest.hexdigest(), "signature": signature["signature"]}
(output / "provenance.signature.json").write_text(json.dumps(envelope, indent=2) + "\n")
print(f"created signed negative projection using frozen doh@{old_version} and current package digest", flush=True)
