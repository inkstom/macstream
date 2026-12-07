#!/usr/bin/env python3
"""Build cmd/macstream/tundra_modules.json from the Techstream 18.00.008 map.

Usage: python3 script/tundra-modules.py Techstream-18.00.008-map > cmd/macstream/tundra_modules.json

Reads the map's 2023 Tundra CSVs and catalog.sqlite. The output lists, for the three North American
2023 Tundra profiles, each profile's ECU menu, every module's catalog field rows (the All Data source)
and the module's named Data List groups as ordered references to those rows, plus Customize groups for the
settings whose current choice is a Data List field.

Numbers need decimal places and a sign mode that the map does not export. For the fields covered by
macstream-tundra-display-checks.csv (outputs of Techstream's own formatter) they are fitted here, and
the build fails unless the fitted values reproduce every one of those outputs.
"""
import collections
import csv
import json
import re
import sqlite3
import sys
from pathlib import Path

ALL = "12479,12480,12481"
MENU_ACTIONS = {"All Data", "Custom List", "New Custom List", "New"}  # menu commands, not packaged lists


def rows(name):
    with open(Path(sys.argv[1]) / name, encoding="utf-8-sig", newline="") as f:
        return list(csv.DictReader(f))


def profiles(text):
    return [int(p) for p in text.split(",")]


# Techstream's scaling, as the map's read_recorded_frames.py reproduces it; Go's decodeField must agree.
def scaled(raw, width, sign, multiplier, divisor, offset):
    sign_bit = 1 << (width - 1)
    if raw & sign_bit and sign == 1:
        raw = (raw & (sign_bit - 1)) - sign_bit
    elif raw & sign_bit and sign == 3:
        raw = -(raw & (sign_bit - 1))
    product = raw * multiplier
    if divisor not in (0, 1):
        quotient = abs(product) // abs(divisor)
        product = -quotient if (product < 0) != (divisor < 0) else quotient
    value = (product + offset) & 0xFFFFFFFF
    return value - 0x100000000 if value >= 0x80000000 else value


def decimal(value, places):
    whole, fraction = divmod(abs(value), 10**places)
    return ("-" if value < 0 else "") + (f"{whole}.{fraction:0{places}d}" if places else str(whole))


# Native fits the numeric fields with display checks: decimal places, sign mode and end-label thresholds.
def fit_numbers(scales):
    checks = collections.defaultdict(list)
    for r in rows("macstream-tundra-display-checks.csv"):
        if r["display_kind"] in ("2", "13"):
            checks[(r["ecu_file"], r["section"], r["field_row"])].append(r)
    fitted = {}
    for key, rs in checks.items():
        width, (m, d, o) = int(rs[0]["bit_width"]), scales.get(key, (1, 1, 0))
        numbers = [r for r in rs if r["display_status"] == "decimal"]
        texts = {r["native_display_text"].strip() for r in numbers}
        places = {len(t.split(".")[1]) if "." in t else 0 for t in texts}
        signs = [s for s in (0, 1, 3) for p in places
                 if all(decimal(scaled(int(r["raw_scalar"]), width, s, m, d, o), p) == r["native_display_text"].strip() for r in numbers)]
        if len(places) != 1 or not signs:
            sys.exit(f"no decimal places and sign mode reproduce the native outputs for {key}")
        fit = {"dec": places.pop(), "sign": signs[0]}
        lower = [int(r["raw_scalar"]) for r in rs if r["display_status"] == "lower threshold label"]
        upper = [int(r["raw_scalar"]) for r in rs if r["display_status"] == "upper threshold label"]
        if lower or upper:
            low, high = max(lower, default=-1), min(upper, default=1 << width)
            plain = [int(r["raw_scalar"]) for r in numbers]
            # The thresholds are exact only when the neighbouring raw values were checked as plain numbers.
            if (lower and low + 1 not in plain) or (upper and high - 1 not in plain):
                sys.exit(f"end-label thresholds for {key} are not pinned by the checks")
            fit["range"] = [low, high]
        fitted[key] = fit
    return fitted


menu = rows("2023-tundra-modules.csv")
values = rows("2023-tundra-display-values.csv")
bits = {(r["ecu_file"], r["ddb_section"], r["ddb_row"]): [int(r["bit_start_raw"]), int(r["bit_end_raw"])]
        for r in rows("2023-tundra-field-inventory.csv") if r["bit_start_raw"]}
excluded = {(r["ecu_file"], r["section"], r["field_row"]) for r in rows("2023-tundra-all-data-exclusions.csv")}
with sqlite3.connect(f"file:{Path(sys.argv[1]) / 'catalog.sqlite'}?mode=ro", uri=True) as db:
    scales = {(f, str(s), str(r)): (m, d, o) for f, s, r, m, d, o in db.execute(
        "SELECT ecu_file, section, field_row, multiplier, divisor, offset FROM field_definition WHERE region = 'NA'")}
    # Parameter Information: the last English kind 2 help part for the field's help ID, as Techstream shows it.
    helps = {(f, str(s), str(r)): t.strip() for f, s, r, t in db.execute(
        "SELECT h.ecu_file, h.section, h.field_row, t.text FROM field_help h"
        " JOIN reading_help_part p ON p.region = h.region AND p.help_id = h.help_id AND p.part_kind = 2"
        " JOIN reading_help_text t ON t.region = h.region AND t.language = 'English' AND t.text_key = p.text_key"
        " WHERE h.region = 'NA' ORDER BY p.source_row")}
numbers = fit_numbers(scales)
# The power and lighting export carries native number formats; add the ones the display checks did not cover.
for r in rows("2023-tundra-power-and-lighting.csv"):
    if r["display_kind"] in ("2", "13"):
        numbers.setdefault((r["ecu_file"], r["section"], r["source_row"]), {"dec": int(r["decimal_places"]), "sign": int(r["sign_mode"])})


def says_more(label, help):
    """Most help text restates the label, as in "Status of the <label> /OFF or ON"; keep only text that adds to it."""
    words = lambda s: re.sub(r"[^a-z0-9]", "", s.lower())
    return bool(help) and words(re.sub(r"^status of (the )?", "", help, flags=re.I).split(" /")[0]) != words(label)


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
    # scale: multiplier, divisor and offset when not 1, 1, 0. dec, sign, range: only where fitted above.
    # help: Techstream's Parameter Information text, where it says more than the label.
    scale = scales.get(key, (1, 1, 0))
    field = {"label": r["label"], "unit": r["catalog_default_unit"], "did": r["catalog_did"], "bits": bits.get(key),
             "kind": int(r["catalog_display_kind"] or 0), "states": json.loads(r["display_value_label_pairs"] or "[]"),
             "scale": list(scale) if scale != (1, 1, 0) else None, **numbers.get(key, {}),
             "help": helps.get(key) if says_more(r["label"], helps.get(key)) else None}
    field = {k: v for k, v in field.items() if v or k == "dec"}  # most rows have no unit or states; keep the embed small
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

# Customize settings whose current choice is a Data List field: the map's audit links each North American setting to
# exactly one field by identifier, bits, caption and choice labels. One group per Customize function group.
function_groups = {r["group_key"]: r["group_label"] for r in rows("customize-function-groups.csv") if r["region"] == "NA"}
settings = {r["setting_row"]: r for r in rows("customize-settings.csv") if r["region"] == "NA"}
customize = {}
for r in sorted(rows("customize-reading-match-coverage.csv"), key=lambda r: int(r["setting_row"])):
    if r["region"] != "NA" or r["match_count"] != "1":
        continue
    match = json.loads(r["matched_fields_json"])[0]
    key = (match["ecu_file"], str(match["section"]), str(match["field_row"]))
    if key not in fields_at:  # the setting's field is in another vehicle's ECU file
        continue
    setting = settings[r["setting_row"]]
    name = "Customize: " + (setting["my_settings_group_label"] or function_groups[setting["group_key"]])
    group = customize.get((r["category"], name))
    if group is None:
        group = customize[(r["category"], name)] = {"name": name, "members": []}
        modules[int(r["category"])]["groups"].append(group)
    group["members"].append({"n": len(group["members"]) + 1, "f": fields_at[key]})

names = {}
for r in menu:
    names.setdefault(int(r["profile"]), {"id": int(r["profile"]), "name": r["configuration"], "modules": []})["modules"].append(int(r["category_key"]))

json.dump({"source": "Techstream 18.00.008, North American catalog", "profiles": list(names.values()),
           "modules": list(modules.values())}, sys.stdout, ensure_ascii=False, separators=(",", ":"))
sys.stdout.write("\n")
