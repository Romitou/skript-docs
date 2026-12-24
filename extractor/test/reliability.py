#!/usr/bin/env python3
"""Compares a parser that only knows the exports (SkriptStandalone) with the real add-ons.

  extractor/test/reliability.py --results <dir> --engine http://127.0.0.1:8080 [--markdown out.md] [--errors slug]

<dir> holds one folder per add-on (slug), as `scanner extract --out` fills it, with tries.json: every script
that ExampleChecker read, and whether the add-on accepted it (SKMC_EXAMPLES_TRIES, see ExporterPlugin.java).
These scripts are the add-on's own examples, in several events. The engine must have been started on exports of
the same extraction. Nothing of it is used to make the export: the exporter never looks at the examples.
"""
import argparse, collections, concurrent.futures, json, pathlib, sys, urllib.error, urllib.request

arguments = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
arguments.add_argument("--results", required=True, type=pathlib.Path)
arguments.add_argument("--engine", required=True)
arguments.add_argument("--markdown", type=pathlib.Path)
arguments.add_argument("--errors", help="list the differences of this add-on, or of all")
arguments.add_argument("--only", help="only this add-on")
arguments.add_argument("--refused", type=int, default=300, help="most refused scripts to compare for each add-on")
options = arguments.parse_args()

opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def parse(slug, script):
    request = urllib.request.Request(options.engine + "/parse", json.dumps({"code": script, "addons": [slug]}).encode(),
                                     {"Content-Type": "application/json"})
    with opener.open(request, timeout=60) as response:
        result = json.load(response)
    if not result["addons"]["recognized"]:
        sys.exit(f"The engine does not recognize {slug}: {result['addons']}")
    errors = [entry["message"] for entry in result["results"] if entry["type"] == "error"]
    return result["errorCount"] == 0 and result["structureCount"] > 0, errors


def compare(slug, tries):
    counts = collections.Counter()
    differences = []
    with concurrent.futures.ThreadPoolExecutor(6) as pool:
        for tried, (accepted, errors) in zip(tries, pool.map(lambda tried: parse(slug, tried["script"]), tries)):
            counts[tried["accepted"], accepted] += 1
            if tried["accepted"] != accepted:
                differences.append((tried["script"], accepted, errors))
    return counts, differences


def sample(tries):
    """All the accepted scripts, and refused ones taken evenly: an example is refused in most of the events."""
    accepted, refused = [t for t in tries if t["accepted"]], [t for t in tries if not t["accepted"]]
    step = max(1, len(refused) / options.refused)
    return accepted + [refused[int(i * step)] for i in range(min(len(refused), options.refused))]


def percent(part, total):
    return f"{100 * part / total:.0f} %" if total else "–"


rows, everything = [], collections.Counter()
for folder in sorted(options.results.iterdir()):
    path = folder / "tries.json"
    if not path.is_file() or options.only and folder.name != options.only:
        continue
    tries = json.loads(path.read_text())
    if not tries:
        continue
    counts, differences = compare(folder.name, sample(tries))
    everything += counts
    rows.append((folder.name, counts))
    if options.errors in (folder.name, "all"):
        for script, accepted, errors in differences:
            print(folder.name, "MISSED ERROR" if accepted else "WRONG ERROR", errors[:1], "\n" + script + "\n")


def line(name, counts):
    right, wrong = counts[True, True] + counts[True, False], counts[False, True] + counts[False, False]
    return (f"| {name} | {right + wrong} | {percent(counts[True, True], right)} ({counts[True, False]}) "
            f"| {percent(counts[False, False], wrong)} ({counts[False, True]}) |")


rows.sort(key=lambda row: (-sum(row[1].values()), row[0]))
table = ["| Add-on | Scripts | Scripts justes acceptés (erreurs à tort) | Scripts faux refusés (erreurs manquées) |",
         "|---|---|---|---|", line("**Total**", everything)] + [line(*row) for row in rows]
if options.markdown:
    options.markdown.write_text("\n".join(table) + "\n")
if not options.errors:
    print("\n".join(table))
