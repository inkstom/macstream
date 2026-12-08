#!/usr/bin/env python3
"""Build cmd/macstream/tundra_codes.json from the Techstream 18.00.008 map.

Usage: python3 script/tundra-codes.py Techstream-18.00.008-map > cmd/macstream/tundra_codes.json

Keeps Toyota's trouble-code names for every ECU file of the three North American 2023 Tundra profiles,
keyed by ECU file and the seven-character code (five-character code plus failure type byte).
"""
import csv
import json
import sys
from pathlib import Path

codes = {}
with open(Path(sys.argv[1]) / "2023-tundra-diagnostic-codes.csv", encoding="utf-8-sig", newline="") as f:
    for r in csv.DictReader(f):
        table = codes.setdefault(r["ecu_file"], {})
        name = r["name"].strip()
        if not name or name == r["code_text"][:5]:  # a few rows carry the code itself as a placeholder name
            continue
        detail = r["detail_text"].strip()
        table.setdefault(r["code_text"], f"{name} · {detail}" if detail else name)

json.dump(codes, sys.stdout, ensure_ascii=False, separators=(",", ":"), sort_keys=True)
sys.stdout.write("\n")
