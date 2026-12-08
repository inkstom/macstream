#!/usr/bin/env python3
"""Build internal/diag/monitor_tests.json from the Techstream 18.00.008 map.

Usage: python3 script/monitor-tests.py Techstream-18.00.008-map > internal/diag/monitor_tests.json

Keeps Toyota's North American names and scaling for OBD-II mode 06 test results (RegulateECU.ddb sections 27
and 29, keyed by monitor ID, test ID and scaling ID as hex "MMTTSS"), and which readiness monitor each monitor ID
belongs to (Engine_P5.ddb current-cycle readiness rows and their detail groups).
"""
import json
import sqlite3
import sys
from pathlib import Path

db = sqlite3.connect(Path(sys.argv[1]) / "catalog.sqlite")
tests = {}
for label, mid, tid, sid, variant, a, b, c, unit, scaling in db.execute(
        """SELECT d.label, d.monitor_id, d.test_id, d.scaling_id, d.variant_flag,
                  s.coefficient_a, s.coefficient_b, s.coefficient_c, s.unit, s.raw_hex
           FROM monitor_result_definition d LEFT JOIN monitor_scaling s
             ON s.region = d.region AND s.ecu_file = d.ecu_file AND s.section = 29 AND s.scaling_id = d.scaling_id
           WHERE d.region = 'NA' AND d.ecu_file = 'RegulateECU.ddb' AND d.section = 27"""):
    test = {"Name": label}
    sign, digits = bytes.fromhex(scaling)[17:19] if scaling else (None, None)
    # Techstream skips variant 2 and converts only sign modes 0 and 1 with up to four decimals.
    if scaling and variant != 2 and sign in (0, 1) and digits <= 4:
        test.update(Unit=unit, A=a, B=b, C=c, Signed=sign == 1, Digits=digits)
    tests[f"{mid:02X}{tid:02X}{sid:02X}"] = test

monitors = {}
for label, mid in db.execute(
        """SELECT s.label, l.detail_id FROM monitor_status s JOIN monitor_detail_link l
             ON l.region = s.region AND l.ecu_file = s.ecu_file AND l.link_group = s.second_link_group
           WHERE s.region = 'NA' AND s.ecu_file = 'Engine_P5.ddb' AND s.pid = 65 AND s.second_link_group > 0"""):
    monitors.setdefault(f"{mid:02X}", label)

json.dump({"Monitors": monitors, "Tests": tests}, sys.stdout, ensure_ascii=False, separators=(",", ":"), sort_keys=True)
sys.stdout.write("\n")
