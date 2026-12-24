#!/usr/bin/env bash
# End-to-end check of an extractor image: runs it, sandboxed like the scanner does, on the test
# add-on (../test-addon) and checks what the exporter attributed to it.
#
#   extractor/test/run.sh [image]          (default skript-docs-extractor:26.3-skript2.17.1)
#
# The test add-on is compiled against the image's own Skript, and for Java 8 on a Skript older than
# 2.14 (the fallback images), as add-ons of that time were.
#
# Needs Docker, Maven (to build the test add-on) and Python 3. Used by .github/workflows/images.yml.
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
IMAGE="${1:-skript-docs-extractor:26.3-skript2.17.1}"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

skript="$(docker image inspect -f '{{index .Config.Labels "fr.skript-mc.extractor.skript"}}' "$IMAGE")"
profile=()
if [ "$(printf '%s\n' "$skript" 2.14 | sort -V | head -1)" != 2.14 ]; then
  profile=(-Plegacy)
fi
# A build folder of its own: several images may be checked at once.
(cd "$HERE/../test-addon" && mvn -q -B package -Dskript.version="$skript" -DbuildDirectory="$WORK/target" ${profile[@]+"${profile[@]}"})
mkdir -p "$WORK/input" "$WORK/output"
chmod 0755 "$WORK" "$WORK/input"
chmod 0777 "$WORK/output"
cp "$WORK/target/skmc-test-addon.jar" "$WORK/input/"

# Same sandbox as scanner/run.go (DockerArgs).
docker run --rm --network none --read-only \
  --tmpfs /work:rw,exec,size=1g,mode=1777 --tmpfs /tmp:rw,exec,size=256m,mode=1777 \
  --cap-drop ALL --security-opt no-new-privileges --pids-limit 512 --memory 1536m --memory-swap 1536m \
  --hostname skmc-extractor --add-host skmc-extractor:127.0.0.1 \
  -v "$WORK/input:/input:ro" -v "$WORK/output:/output" \
  -e SKMC_EXPORT_TARGET=SkmcTestAddon "$IMAGE" > "$WORK/server.log" 2>&1 || {
    tail -50 "$WORK/server.log"
    echo "The container failed" >&2
    exit 1
  }

# The legacy exporter does not check the examples.
checked=1
[ "${#profile[@]}" -eq 0 ] || checked=0
python3 - "$WORK/output/export.json" "$WORK/output/examples.json" "$checked" <<'PY'
import json, os, sys

export = json.load(open(sys.argv[1]))
assert "error" not in export, export.get("error")
assert export["format"] == "skmc-syntax-export", export.get("format")
assert export["source"]["plugin"] == "SkmcTestAddon" and export["source"]["version"] == "1.2.3", export["source"]

def only(category):
    items = export[category]
    assert len(items) == 1, f"{category}: expected one element of the test add-on, got {[i['id'] for i in items]}"
    return items[0]

assert len(export["effects"]) == 2, [i["id"] for i in export["effects"]]
effect = next(i for i in export["effects"] if i["id"] == "EffTestShout")
assert effect["id"] == "EffTestShout" and effect["name"] == "Skmc Test Shout", effect
assert effect["patterns"] == ["skmc test shout %text%"] and effect["since"] == ["1.0"], effect
assert effect["examples"] == ['skmc test shout "hello"'] and effect["documented"], effect

# A class generated at runtime, whose class loader is no plugin's, is attributed through what it extends.
generated = next(i for i in export["effects"] if i["id"] == "EffTestGenerated")
assert generated["patterns"] == ["skmc test generated"] and not generated["documented"], generated

expression = only("expressions")
assert expression["id"] == "ExprTestAnswer" and expression["name"] == "Test Answer", expression
assert not expression["documented"] and expression["returnType"] == "integer", expression

event = only("events")
assert event["name"] == "On Skmc test jump" and event["since"] == ["1.1"], event
assert event["cancellable"], event

kind = only("types")
assert kind["id"] == "skmctestthing" and kind["name"] == "Skmc Test Thing", kind

# Nothing of Skript's own: everything else is empty.
for category in ("conditions", "sections", "structures", "functions"):
    assert export[category] == [], f"{category}: {export[category]}"
stats = export["stats"]
# The event is on SimpleEvent with a Paper event: attributed without other proof, and counted (some
# Skript versions record the class that registered it, which settles it).
assert stats["total"] == 5 and stats["undocumented"] == 2 and stats["ambiguous"] in (0, 1), stats

if sys.argv[3] == "1":
    # What the exporter found out by parsing lines with the add-on.
    assert effect["parsing"]["patterns"] == [{"pattern": "skmc test shout %string%"}], effect["parsing"]
    assert "onlyIn" not in effect["parsing"], effect["parsing"]
    parsing = expression["parsing"]
    assert parsing["patterns"] == [{"pattern": "[the] skmc test answer", "single": True}], parsing
    assert parsing["returns"] == "long" and parsing["changers"] == {}, parsing
    values = event["parsing"]["values"]
    assert "player" in values and "location" in values and "inventoryaction" not in values, values
    assert kind["codeName"] == "skmctestthing" and "string" not in kind["parsing"]["from"], kind
    checks = json.load(open(sys.argv[2]))
    assert checks["format"] == "skmc-example-check" and checks["formatVersion"] == 1, checks
    results = {r["category"]: r for r in checks["results"]}
    assert len(checks["results"]) == 2, checks["results"]
    right, wrong = results["effects"], results["events"]
    assert export["effects"][right["index"]]["id"] == "EffTestShout", right
    assert right["status"] == "accepted" and right["context"] == "on load" and "error" not in right, right
    assert wrong["status"] == "refused" and wrong["error"], wrong
else:
    assert "parsing" not in effect, "the legacy exporter now fills parsing: test it"
    assert not os.path.exists(sys.argv[2]), "the legacy exporter now checks examples: test it"
print(f"OK: {stats['total']} elements of {export['source']['plugin']} on Minecraft {export['source']['minecraftVersion']}, Skript {export['source']['skriptVersion']}")
PY
