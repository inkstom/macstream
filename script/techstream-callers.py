#!/usr/bin/env python3
"""Reconcile Techstream 18.00.008 caller evidence. Read only the offline map."""
import csv
import sys
from collections import defaultdict
from pathlib import Path

if len(sys.argv) != 2 or not __debug__:
    sys.exit("Usage: python3 script/techstream-callers.py Techstream-18.00.008-map")
root = Path(sys.argv[1])


def rows(name):
    with (root / (name + ".csv")).open(encoding="utf-8-sig", newline="") as f:
        return list(csv.DictReader(f))


def indexed(name):
    data = rows(name)
    result = {r["operation"]: r for r in data}
    assert len(result) == len(data), f"Duplicate operation in {name}"
    return result


def values(cell):
    return set(cell.split(" | ")) if cell else set()


artifacts = 0
for p in root.rglob("*"):
    if p.is_symlink() or not p.is_file():
        continue
    with p.open("rb") as f:
        if f.read(2) == b"MZ" or p.suffix.lower() in {
            ".cab", ".msi", ".zip", ".dll", ".exe", ".ocx", ".log", ".trc", ".trace", ".etl", ".pcap", ".pcapng", ".dmp"
        }:
            artifacts += 1
print(f"Map binaries, archives or trace candidates needing separate review: {artifacts}")

coverage = indexed("operation-api-coverage")
handlers = rows("diagnostic-operation-handlers")
assert len(coverage) == 172 and coverage.keys() == {r["operation_key"] for r in handlers}
paths = defaultdict(set)
for r in rows("command-api-operation-paths"):
    op = r["operation"]
    for side in ("request", "response"):
        assert r[side + "_class"] == coverage[op][f"literal_{side}_classes"], op
    paths[r["export"]].add(op)
api = set().union(*paths.values())
columns = ("direct_exports", "exports_via_public_wrapper", "exports_via_private_helper")
assert {(name, op) for name, ids in paths.items() for op in ids} == {
    (name, op) for op, r in coverage.items() for col in columns for name in values(r[col])
}, "API path and coverage tables disagree"
children = {r["child_operation"] for r in rows("drive-recorder-child-operations")}
assert children == {op for op, r in coverage.items() if r["verified_parent_operation"]} == {"97", "98", "101"}
alternate = {op for op, r in coverage.items() if r["alternate_component_api"]}
assert alternate == {"10", "56", "150"} and alternate - api == {"150"}
known = api | children | alternate
missing = coverage.keys() - known
gaps = indexed("unresolved-operation-callers")
scope = indexed("tundra-open-operation-scope")
assert missing == gaps.keys() == scope.keys() and len(missing) == 14, sorted(missing, key=int)
print(f"{len(api)} CommandAPI, {len(known)}/{len(coverage)} total, {len(missing)} unresolved")

# Join on the decorated export, never on a coincidentally equal selector number.
old, current, changes = set(), set(), set()
for r in rows("main-selector-api-paths"):
    before = values(r["catalog_operations_reachable_via_export"])
    after = paths.get(r["command_api_export"], set())
    old.update(before)
    current.update(after)
    if before != after:
        changes.add(r["application_selector"])
        assert after == before | {"20"}, r["application_selector"]
assert changes == {"20", "521", "559"} and current - old == {"20"} and not current & missing
print(f"Selector reach: {len(old)} -> {len(current)} IDs; add 20 for {', '.join(sorted(changes))}")

files = {r["filename"].lower() for r in rows("executable-inventory")}
deps = rows("component-dependencies")
assert len(deps) == 2866 and len(files) == 554, "Incomplete component inventory"
assert not {r["dependency"].lower() for r in deps} & {r["registered_handler"] for r in gaps.values()}
clients = rows("controller-client-imports")
assert {r["importer"] for r in deps if r["dependency"].lower() == "diagcommctrlmain.dll"} == {
    r["component"] for r in clients
}
for r in clients:
    if r["named_import"].startswith("?CommandExecute@"):
        sites = values(r["call_rvas"])
        assert len(sites) == int(r["direct_indirect_call_encodings"])
        print(f"{Path(r['component']).name}: {len(sites)} CommandExecute sites")
assert {r["operation"] for r in rows("remaining-command-imports")} == {"150"}
# Each recorded default-argument wrapper calls its own constructor two bytes into the routine.
refs = rows("unresolved-command-class-references")
wrappers = rows("unresolved-constructor-wrappers")
assert len(refs) == 200 and len(wrappers) == 16
assert {(r["library"], r["class"], r["internal_references"]) for r in refs if r["internal_references"]} == {
    (r["library"], r["command_class"], f"call RVA {int(r['wrapper_rva'], 16) + 2:x}") for r in wrappers
}, "Unaccounted constructor reference"

nested = rows("nested-setup-binary-checks")
assert len(nested) == 39 and not any(
    r["matched_diagnostic_libraries"] or r["matched_operation_literals"] for r in nested
)

print("ID  request  response  handler  entry  NA exact/fallback/absent")
for op in sorted(missing, key=int):
    g, t, c = gaps[op], scope[op], coverage[op]
    assert not g["named_constructor_importers"] and not c["main_executable_imports"], op
    for side in ("request", "response"):
        name = g[side + "_class"]
        assert name == c[f"literal_{side}_classes"] and bool(name) == (op != "171"), op
    dll = g["registered_handler"]
    entry = "Execute exported" if dll in files else "missing payload"
    assert dll == t["named_handler"] and entry == g["handler_evidence"], op
    assert {(r["region"], r["library"], r["entry_point_evidence"]) for r in handlers if r["operation_key"] == op} == {
        (region, dll, entry) for region in values(c["catalog_regions"])
    }, op
    counts = [t[k] for k in ("exact_matches", "fallback_matches", "no_registration")]
    assert sum(map(int, counts)) == int(t["distinct_tundra_categories"]) == 57, op
    print(op, g["request_class"] or "?", g["response_class"] or "?", dll, entry, "/".join(counts))
