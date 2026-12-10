# CANExplorer: what MacStream can reuse

[AKJ7/CANExplorer](https://github.com/AKJ7/CANExplorer) v1.13.0 (commit 3b62651, 2026-12-05). MIT, so ported code needs the copyright line kept. Local clone: `~/code/reference/CANExplorer`.

It is a Python/QML general-purpose bus tool (about 170k lines). It has nothing Toyota-specific and no DTC description list. MacStream is Go/AppKit, so reuse means porting algorithms or running CANExplorer next to MacStream, not importing code.

## Worth taking

| Idea | Their file | Where in MacStream | Why |
| --- | --- | --- | --- |
| DID discovery sweep with NRC classification (**built**: Utilities → Identifier discovery) | `core/diagnostics/uds_scan.py` | Utilities | Signal Map knows 239 records. A 0x22 sweep over a Main Body range finds the rest. Positive reply, 0x33 (locked) and 0x22/0x7F (wrong state or session) are flagged as interesting; 0x31 (out of range) is noise. Use 0x22 only. Their `READ_ONLY_SERVICES` list includes 0x10 and 0x27, which are not read-only. |
| Baseline vs action diff | `core/reverse/reactions.py` | Utilities CAN listen, Signal Map Read Again | Formalizes "change one thing, Read Again, Changes only": bits stable during baseline, changed during action, grouped into fields with before/after values. Small and portable. |
| Repeated event markers | `core/reverse/markers.py` | Same | For lock/unlock or door cycles done several times, scores bits that flip at each mark. Stronger evidence than one diff for moving a PROBE record to VERIFIED. |
| Counter and checksum detection | `core/reverse/checksums.py`, `bitstats.py` | CAN listen summary | Marks counter and checksum bytes so they are not shown as "changing data". Toyota frames commonly end in a sum checksum (see opendbc). |
| Correlate with polled OBD values | `core/reverse/obd.py`, `reference.py` | Later, if body CAN becomes visible | Poll RPM or speed while recording and find the same value in broadcast frames. Little use at the OBD port today, because the gateway passes only 0x45A and 0x4E0 when parked. |

## Use as a tool, no port needed

- It reads candump logs, which is what `tundra/tools/capture.mjs` writes. Open `tundra/captures/*.log` in it for the trace, per-ID view, bit statistics and plots.
- python-can `slcan` accepts `socket://<wican>:3333`, so CANExplorer can attach to the WiCAN slcan TCP port directly. Untested here.
- `can-mcp` plus their Claude Code skill (`plugins/canexplorer/skills/can-reverse-engineering`) gives an agent read-only `analyze_identifier`, `extract_field` and `promote_to_dbc` tools. That fits the `findings.md` loop and could turn it into a DBC. Install with `pip install "canexplorer-full[mcp]"`.

## Skip

- J2534 (`core/interfaces/j2534*.py`): MacStream already loads `libj2534.dylib` and `libMVCI.dylib` natively.
- ELM327 BLE: already built in Go.
- Seed/key cracking, SecOC, fuzzing, flashing, gateway attack tooling. These are outside the gated, read-first rules in the interface roadmap.
- DoIP, FlexRay, LIN, J1939, XCP, VW and GM protocols: none of them are on the truck's OBD path.
