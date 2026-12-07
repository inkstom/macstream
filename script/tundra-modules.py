#!/usr/bin/env python3
"""Build cmd/macstream/tundra_modules.json from the Techstream 18.00.008 map.

Usage: python3 script/tundra-modules.py Techstream-18.00.008-map > cmd/macstream/tundra_modules.json

Reads only the map's 2023 Tundra CSVs. The output lists, for the three North American 2023 Tundra
profiles, each profile's ECU menu, every module's catalog field rows (the All Data source) and the
module's named Data List groups as ordered references to those rows.
"""
import csv
import json
import sys
from pathlib import Path

ALL = "12479,12480,12481"
MENU_ACTIONS = {"All Data", "Custom List", "New Custom List", "New"}  # menu commands, not packaged lists


def rows(name):
    with open(Path(sys.argv[1]) / name, encoding="utf-8-sig", newline="") as f:
        return list(csv.DictReader(f))


def profiles(text):
    return [int(p) for p in text.split(",")]


menu = rows("2023-tundra-modules.csv")
values = rows("2023-tundra-display-values.csv")
bits = {(r["ecu_file"], r["ddb_section"], r["ddb_row"]): [int(r["bit_start_raw"]), int(r["bit_end_raw"])]
        for r in rows("2023-tundra-field-inventory.csv") if r["bit_start_raw"]}
excluded = {(r["ecu_file"], r["section"], r["field_row"]) for r in rows("2023-tundra-all-data-exclusions.csv")}

modules, fields_at = {}, {}
for r in menu:
    category = int(r["category_key"])
    modules.setdefault(category, {"category": category, "name": r["module"], "area": r["area"], "file": r["ecu_file"],
                                  "description": r["description"], "fields": [], "groups": []})
for r in values:
    module = modules[int(r["category_key"])]
    key = (r["ecu_file"], r["section"], r["source_row"])
    fields_at[key] = len(module["fields"])
    # bits: the installer's raw numbering, bit 0 being the most significant bit of the first data byte.
    # states: [code, label] pairs from Techstream's display patterns.
    field = {"label": r["label"], "unit": r["catalog_default_unit"], "did": r["catalog_did"], "bits": bits.get(key),
             "kind": int(r["catalog_display_kind"] or 0), "states": json.loads(r["display_value_label_pairs"] or "[]")}
    field = {k: v for k, v in field.items() if v}  # most rows have no unit or states; keep the embed small
    if key in excluded:
        field["allData"] = False
    module["fields"].append(field)

groups = {}
for r in sorted(rows("2023-tundra-group-menu.csv"), key=lambda r: (int(r["category_key"]), int(r["display_order"]))):
    if r["group_label"] in MENU_ACTIONS:
        continue
    group = {"name": r["group_label"], "members": []}
    if r["profiles"] != ALL:
        group["profiles"] = profiles(r["profiles"])
    groups[r["group_row"]] = group
    modules[int(r["category_key"])]["groups"].append(group)
for r in sorted(rows("2023-tundra-group-members.csv"), key=lambda r: int(r["ordinal"])):
    member = {"n": int(r["ordinal"]), "f": fields_at[(r["ecu_file"], r["section"], r["field_row"])]}
    if r["profiles"] != ALL:
        member["p"] = profiles(r["profiles"])
    groups[r["group_row"]]["members"].append(member)
for module in modules.values():
    module["groups"] = [g for g in module["groups"] if g["members"]]  # a few menu entries have no packaged members

names = {}
for r in menu:
    names.setdefault(int(r["profile"]), {"id": int(r["profile"]), "name": r["configuration"], "modules": []})["modules"].append(int(r["category_key"]))

json.dump({"source": "Techstream 18.00.008, North American catalog", "profiles": list(names.values()),
           "modules": list(modules.values())}, sys.stdout, ensure_ascii=False, separators=(",", ":"))
sys.stdout.write("\n")
