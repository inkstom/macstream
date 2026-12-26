"""Optionally annotate macstream-tse JSON with a locally supplied 18.00.008 catalog."""

import argparse
from contextlib import closing, contextmanager
from functools import lru_cache
import json
from pathlib import Path
import shutil
import sqlite3
import sys
from tempfile import TemporaryDirectory
from zipfile import ZipFile


@contextmanager
def database(path):
    # Only copy the database, never execute any companion tools from a map.
    with TemporaryDirectory() as folder:
        if path.suffix.lower() == ".zip":
            with ZipFile(path) as archive:
                entry = archive.getinfo("catalog.sqlite")
                if entry.file_size > 600 * 1024**2:
                    raise ValueError("Catalog exceeds 600 MiB")
                path = Path(folder) / "catalog.sqlite"
                with archive.open(entry) as src, path.open("xb") as dst:
                    shutil.copyfileobj(src, dst)
        with closing(sqlite3.connect(path.resolve().as_uri() + "?mode=ro", uri=True)) as db:
            db.execute("PRAGMA trusted_schema=OFF")
            db.execute("PRAGMA query_only=ON")
            db.row_factory = sqlite3.Row
            yield db


def unique(rows):
    values = list(rows)
    return values[0] if len(values) == 1 else None


def resolve_profile(db, selector):
    if not selector or selector["selector_index"] != 0 or selector["model_id"] in (0, 65535):
        raise ValueError("No completed vehicle selection")
    model_id = selector["model_id"]
    region = unique(row[0] for row in db.execute(
        "SELECT DISTINCT region FROM model_profile WHERE profile=?", (model_id,)))
    if not region:
        raise ValueError("No unique region for this model ID")
    selector["region"] = region
    route = unique(db.execute(
        """SELECT DISTINCT slot2, slot3, model FROM profile_route
           WHERE region=? AND profile=?""", (region, model_id)))
    if route:
        selector["model"] = route[0] if region in ("NA", "JP") else route[2]
        if region == "NA" and route[1] != "-":
            selector["year"] = route[1]


def definitions(db, model_id, category):
    """Profile definitions are independent of saved observations and vehicle fitment."""
    profile = {"selector_index": 0, "model_id": model_id}
    resolve_profile(db, profile)
    region = profile["region"]
    modules = []
    for entry in db.execute(
            """SELECT DISTINCT category_key, module, ecu_file FROM catalog_menu_entry
               WHERE region=? AND profile=? AND (? IS NULL OR category_key=?)
               ORDER BY category_key, module, ecu_file""",
            (region, model_id, category, category)):
        row = dict(entry)
        params = region, entry["ecu_file"]
        row["operation_factors"] = [dict(f) for f in db.execute(
            """SELECT section, source_row, factor_key, name_key, label, display_id
               FROM operation_factor WHERE region=? AND ecu_file=? COLLATE NOCASE
               ORDER BY section, source_row""", params)]
        row["communication_candidates"] = [dict(c) for c in db.execute(
            """SELECT section, source_row, code_text, name, match_rule
               FROM communication_code_candidate WHERE region=? AND ecu_file=? COLLATE NOCASE
               ORDER BY section, source_row""", params)]
        row["behavior_definitions"] = [dict(b) for b in db.execute(
            """SELECT section, source_row, kind, display_code, numeric_code, label,
                      comment, trigger_memo, ffd_group_kind, ffd_group_number
               FROM behavior_definition WHERE region=? AND ecu_file=? COLLATE NOCASE
               ORDER BY section, source_row""", params)]
        modules.append(row)
    return {"profile": profile, "module_definitions": modules}


def annotate(db, event):
    selector = event.get("profile")
    resolve_profile(db, selector)
    model_id, region = selector["model_id"], selector["region"]

    @lru_cache(maxsize=256)
    def lookup_modules(ecu):
        rows = db.execute(
            """SELECT DISTINCT module, ecu_file FROM catalog_menu_entry
               WHERE region=? AND profile=? AND category_key=? ORDER BY module, ecu_file""",
            (region, model_id, ecu))
        return [dict(row) for row in rows]

    for report in event.get("health_checks") or []:
        for row in report["extended_results"] or []:
            row["module_candidates"] = (lookup_modules(row["category_key"])
                                        if row["directory_index"] is not None else [])

    for report in event.get("operation_history") or []:
        report["module_candidates"] = lookup_modules(report["ecu"])

    for report in event.get("behavior_history") or []:
        if report["directory_index"] is not None:
            report["module_candidates"] = lookup_modules(report["ecu"])

    @lru_cache(maxsize=64)
    def definitions_by_code(ecu_file, section):
        index = {}
        rows = db.execute(
            """SELECT section, source_row, code_text, packed_value, name, detail_text
               FROM diagnostic_code WHERE region=? AND ecu_file=? COLLATE NOCASE
               AND section=? ORDER BY source_row""", (region, ecu_file, section))
        for row in rows:
            key = (row["code_text"], row["packed_value"] if section == 65 else None)
            index.setdefault(key, []).append(dict(row))
        return index

    for report in event.get("fault_reports") or []:
        report["module_candidates"] = lookup_modules(report["ecu"])
        module = unique(report["module_candidates"])
        if not module or not module["ecu_file"]:
            continue
        # Match the printed string exactly. The legacy list's numeric
        # members have no verified correspondence to a packed code.
        if report["kind"] == "DTCMon":
            index = definitions_by_code(module["ecu_file"], 5)
            for side in ("first_collection", "second_collection"):
                for row in report[side]["codes"] or []:
                    row["catalog_candidates"] = index.get((row["code"], None), [])
        elif report["kind"] in ("DTCP5", "PreFFD"):
            index = definitions_by_code(module["ecu_file"], 65)
            for row in report.get("faults") or []:
                row["catalog_candidates"] = index.get((row["code"], row["packed_code"]), [])

    for capture in event["captures"]:
        for system in capture["systems"]:
            ecu = system["ecu_id"]
            system["module_candidates"] = lookup_modules(ecu)
            # The ECU owns the scope capture. Its Data List uses unrelated item IDs.
            if capture.get("kind") == "Oscillo":
                continue
            module = unique(system["module_candidates"])
            if not module or not module["ecu_file"]:
                continue
            system.update(module)
            members = []
            group = unique(db.execute(
                """SELECT group_row, filename FROM group_menu_registration
                   WHERE region=? AND category_key=? AND group_label=? AND action_id=0""",
                (region, ecu, system["saved_group"])))
            if group:
                system["group_row"] = group["group_row"]
                members = list(db.execute(
                    """SELECT item_key, ordinal FROM list_member WHERE region=?
                       AND category_key=? AND filename=? COLLATE NOCASE ORDER BY ordinal""",
                    (region, ecu, group["filename"])))
                system["catalog_group_size"] = len(members)
            for signal in system["signals"] or []:
                item = signal["item_id"]
                signal["group_member_position"] = unique(pos for key, pos in members if key == item)
                condition = "i.item_key=?"
                values = [item]
                references = signal.get("references")
                if item == 8500 and references and any(references):
                    # Substituted monitor items use the saved reference triple.
                    mask = 0xffff if signal["definition_revision"] == 2 else 0xffffffff
                    condition = ("i.section=62 AND (i.reference_1 & ?)=? "
                                 "AND i.reference_2=? AND i.reference_3=?")
                    values = [mask, *references]
                fields = db.execute(
                    """SELECT i.section, i.field_row, f.label, h.help_id
                       FROM recorded_field_identity i JOIN field f
                         ON f.region=i.region AND f.ecu_file=i.ecu_file
                         AND f.section=i.section AND f.source_row=i.field_row
                       LEFT JOIN field_help h ON h.region=i.region AND h.ecu_file=i.ecu_file
                         AND h.section=i.section AND h.field_row=i.field_row
                       WHERE i.region=? AND i.ecu_file=? AND """ + condition +
                    " ORDER BY i.section, i.field_row",
                    (region, module["ecu_file"], *values))
                candidates = [dict(row) for row in fields]
                signal["field_candidates"] = candidates
                signal["section"] = unique({row["section"] for row in candidates})
                signal["field_rows"] = [row["field_row"] for row in candidates]
                signal["field_label"] = unique({row["label"] for row in candidates})
                signal["catalog_help_id"] = unique({row["help_id"] for row in candidates})
                help_id = signal["playback_help_id"]
                signal["english_help_title"] = None
                if help_id not in (None, 0, 0xffffffff):
                    signal["english_help_title"] = unique(row[0] for row in db.execute(
                        """SELECT DISTINCT t.text FROM reading_help_part p JOIN reading_help_text t
                           ON t.region=p.region AND t.text_key=p.text_key
                           WHERE p.region=? AND p.help_id=? AND p.part_kind=1
                           AND t.language='English' COLLATE NOCASE""", (region, help_id)))
    return event


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("catalog", type=Path, help="Local catalog.sqlite or map ZIP")
    parser.add_argument("--definitions", type=int, metavar="PROFILE",
                        help="List operation, behavior and communication definitions for a profile")
    parser.add_argument("--category", type=int, help="Limit definitions to one ECU category")
    args = parser.parse_args()
    if args.category is not None and args.definitions is None:
        parser.error("--category requires --definitions")
    try:
        event = json.load(sys.stdin) if args.definitions is None else None
        with database(args.catalog) as db:
            result = (annotate(db, event) if args.definitions is None
                      else definitions(db, args.definitions, args.category))
            json.dump(result, sys.stdout, ensure_ascii=False)
            print()
    except (OSError, ValueError, KeyError, OverflowError, sqlite3.Error) as error:
        parser.exit(1, f"Could not read recording or catalog: {error}\n")
