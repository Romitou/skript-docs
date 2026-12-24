#!/usr/bin/env bash
# Check of an extractor image's export of Skript's own syntaxes (scanner/skript.go): runs it,
# sandboxed like the scanner does, with SKMC_EXPORT_TARGET=Skript and no jar, and checks the result
# looks like Skript's documentation, its hooks included.
#
#   extractor/test/skript.sh [image]          (default skript-docs-extractor:26.3-skript2.17.1)
#
# Needs Docker and Python 3. Used by .github/workflows/images.yml and skript-update.yml.
set -euo pipefail

IMAGE="${1:-skript-docs-extractor:26.3-skript2.17.1}"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

mkdir -p "$WORK/input" "$WORK/output"
chmod 0755 "$WORK" "$WORK/input"
chmod 0777 "$WORK/output"

# Same sandbox as scanner/run.go (DockerArgs).
docker run --rm --network none --read-only \
  --tmpfs /work:rw,exec,size=1g,mode=1777 --tmpfs /tmp:rw,exec,size=256m,mode=1777 \
  --cap-drop ALL --security-opt no-new-privileges --pids-limit 512 --memory 1536m --memory-swap 1536m \
  --hostname skmc-extractor --add-host skmc-extractor:127.0.0.1 \
  -v "$WORK/input:/input:ro" -v "$WORK/output:/output" \
  -e SKMC_EXPORT_TARGET=Skript "$IMAGE" > "$WORK/server.log" 2>&1 || {
    tail -50 "$WORK/server.log"
    echo "The container failed" >&2
    exit 1
  }

python3 - "$WORK/output/export.json" <<'PY'
import json, sys

export = json.load(open(sys.argv[1]))
assert "error" not in export, export.get("error")
assert export["source"]["plugin"] == "Skript", export["source"]
assert export["source"]["version"] == export["source"]["skriptVersion"], export["source"]
stats = export["stats"]
# Skript 2.17 registers about 1 200 documented elements.
assert stats["total"] > 900, stats

ids = {category: {item["id"] for item in export[category]}
       for category in ("events", "conditions", "effects", "expressions", "sections", "structures", "types", "functions")}
for category, wanted in {
    "effects": {"EffBroadcast", "EffCancelEvent"},
    "expressions": {"ExprBalance", "ExprRegion"},  # Vault and regions hooks, forced without their plugins
    "structures": {"StructCommand", "StructFunction"},
    "types": {"player", "money", "region"},
    "functions": {"abs", "location"},
}.items():
    missing = wanted - ids[category]
    assert not missing, f"{category}: missing {sorted(missing)}"
for category, values in ids.items():
    assert len(values) == len(export[category]), f"{category}: duplicate ids"
print(f"OK: {stats['total']} elements of Skript {export['source']['version']} on Minecraft {export['source']['minecraftVersion']}")
PY
