# Techstream 18.00.008 workflow coverage

The local map's `workflow-validation.csv` indexes 90 English topics and four additional Japanese topics. The map reports partial decoding for 81 English topics and help routing alone for nine. These counts describe evidence in the map. They do not measure implementation or prove that the help index covers every executable path.

## Static evidence

The map's executable inventory contains 611 paths (574 DLL, 28 EXE, five SYS, four OCX), 554 case-insensitive filenames and 581 distinct hashes. Of those paths, 424 are under Techstream_Bin. These counts measure file inventory only.

REA inspected the [installer identified in the README](../README.md#reverse-engineering-findings). The nested setup executable has SHA-256 `3a799de327e9ef46dffae8a066ad000ee899a0e1bbedbd9bd090dd690186bc46`. Static cabinet extraction matched the map hashes for Techstream_Bin/GTSFileController.dll (`4c769d8da3fb6747e12e2e6c8bae84e722dcbaa8aa14e79e467b27e77933855b`) and DatMonCommon.dll (`69b4984cff21632ace4e6b16829cb5197b68c169d3d2f3b0a832fca6ecf05118`). Matching hashes establish build identity only.

Hopper found 189 GFC export names in the file controller. In that image, the routine at 0x1008E1C0 uses the Data List section identifier 0xFFFFFF05 and revision 0x1021. Both record paths through 0x1008E2A0 and 0x1005DF50 contain the 0x50 trailer size. The following getter wrappers share a call to 0x100B4C70. Addresses are preferred virtual addresses for this build. The call targets alone do not verify the layouts of their return values.

| Stored record | Getter | Next handler |
| --- | --- | --- |
| Health Check | 0x100B6080 | 0x10046DC0 |
| Timestamp | 0x100B66E0 | 0x10051E20 |
| Data List | 0x100B69B0 | 0x1001D6D0 |
| Recorded Active Test | 0x100B6A90 | 0x1001DAB0 |
| Drive Recorder | 0x100B6B70 | 0x1001DF60 |
| Operation history | 0x100B6E10 | 0x1001EB20 |
| CAN bus check | 0x100B75D0 | 0x1000A490 |
| Dual Data List | 0x100B7A50 | 0x1001B670 |
| Recorded dual Active Test | 0x100B7C30 | 0x1001F6E0 |

## Offline recording reader

In **Saved Data → Open .tse…**, select an event and choose a capture. **Play** advances through the recorded packet times. **Previous**, **Next** and the slider let you review a single step. Repeated ticks remain separate within a system. The table shows all definitions, including blank rows when a definition has no sample. Row numbers start at one. Packet numbers start at zero.

**Jump to flag** looks up each ECU's latest packet at or before the marker. Outside its recording range an ECU keeps its prior position and the viewer shows a warning. At tick 1041 in the synthetic dual flag event, the two systems show ticks 1041 and 1017. The viewer preserves unsigned rollover for short captures. It rejects ambiguous spans of at least half a 32-bit clock and backwards jumps. The timer uses a 16 ms minimum between steps, so use the packet ticks for timing measurements.

Playback uses an in-memory event and independent cursors. Closing the viewer releases them. The original event, current vehicle profile and Saved Data library stay unchanged.

### Recorded values, graphs and snapshots

**Display** uses the recorded scale or state vocabulary. The signal's unit stays alongside the display and raw data. For kind 0 the viewer shows the six-place snapshot value. A dash indicates an unsupported format or a missing sample. The stored text for a valid empty byte sequence can be blank. The JSON export keeps display text, the reason for a missing value, snapshot text and raw samples separate.

Select a numeric row to graph it. Click or drag on the plot to seek. The horizontal axis starts at the first packet in the capture. A system that starts later leaves a gap. The graph uses converted values for kinds 0–2, binary32 for kind 28 and raw counts for other scalar formats. A nonfinite or out-of-range floating-point series has no graph. Large series keep the first, lowest, highest and last sample in each horizontal bucket. The cursor still uses the complete packet timeline.

Select one or more rows from one ECU and choose **Export Snapshot…**. The UTF-8 table uses tabs, CRLF, signal names, units and a first-column clock. Each packet is one row. Kinds 0–2 support zero through six decimal places for numeric export. Kind 28 uses its floating-point text. Selection order follows the table. Files with multiple ECU clocks require separate exports. The title uses a US-style date and a 24-hour time from the eight recorded time words when they form a valid date. Missing dates stay blank. Actual Windows locale behavior and native packet grouping still need comparison.

Static inspection of CommandAPI.dll (SHA-256 `43913a3baeef678b70dd3f7a533575824d9d88e2acb61acb23702983e5b337f3`) located ConvertData at 0x10005F70 and the state path through 0x100CADC7 and 0x100CA772. The local map supplies the conversion rules and independent numeric results. Display support covers kinds 1, 2, 3, 4, 6, 13, 20, 22, 24, 25, 28, 31 and 32. Items 337 and 10000 remain outside this display path.

### Health Checks

Choose a visit from the same menu to review its stored results. **List 1** and **List 2** preserve the two separate report lists. **Codes 1** and **Codes 2** are separate collections within one ECU. Their relationship to the Enhanced and Generic tabs still needs verification. A repeated code stays with the ECU and source that reported it. **Unmatched ECU** indicates a category missing from the event directory. The optional catalog lookup leaves that category unresolved.

Freeze-frame rows show the stored text and raw sample under its fault code. The permanent-code indicator comes from the saved report flag. Calibration availability reflects a stored result at the time of the visit. No update service is contacted. The table displays up to 10,000 rows or 4 MiB of text per report and indicates truncation.

The file controller paths at 0x1006B340 and 0x1009C730 and the map's report examples informed the 0x1027 reader. It distinguishes an absent Health Check section from an enabled empty section and supports body modes 0 and 1. It tries two-byte permanent descriptor keys, then four-byte keys on a section parse failure. Unknown supplemental groups, conversion details, parts of the permanent descriptors and trailer metadata are skipped. This is a read-only view of the supported fields.

### Time Stamp reports

Choose **Time Stamp** in the recording menu. Each report shows its own saved clock, followed by the available detail text and systems in file order. A system heading groups its standard codes, Phase 5 faults and captured samples. The ECU column stays blank because the stored system word has no verified address mapping. The report time alone cannot establish when a fault occurred.

The reader checks the presence bit in the second flag byte, the boundaries from TimeStamp to ROBCommon and the 0xFFFFFF12 section header with revision 0x1027. The JSON field `time_stamps` preserves the eight report time words, paired details, groups of twelve, nested standard entries and the fault fields supported by the Health Check reader. The viewer shares the Health Check display limits. Trailer bytes and some conversion metadata are skipped. Clock source, elapsed time, key cycle, distance, area filters and other revisions still need verification.

### CAN Bus Check and communication faults

Each saved CAN scan has two views in the recording menu. **CAN Bus Check** keeps the stored groups and member rows together. Use the second menu to isolate one group. An ECU that appears under two groups stays in both. The raw fields do not establish whether a system was expected, disappeared or never responded. MacStream does not infer a connection color or a lost-communication duration from these fields.

**Communication Malfunction** shows the system that reported each DTC. The system named in the description may be the one it lost contact with. Playback takes the fourth group list as saved, preserves duplicates and appends the saved suffix only when the flag equals 1. The JSON field `can_bus` includes both the stored and displayed descriptions. The menu filters by reporting system.

The CanBus section ends at DualData and uses mask 0x20 in flag byte three. Static inspection of GTSFileController at 0x10089640 and 0x1005C900 confirmed the four, four and two byte header transfers, calls into the list routines at 0x100896E0 and 0x1005C9A0 and the writer's 0x1005 revision. The map and fixtures supply the 0xFFFFFF16 tag and collection layouts.

### Operation History

Select the ECU and visit in the recording menu. The second menu filters standard and extended groups by position. The report clock describes the saved visit. The time of an individual operation, CPU resets, key cycles and a reliable link between an entry and its catalog factor still need a real scan with matching screen evidence. The viewer keeps file order and shows the saved labels. The JSON field `operation_history` also includes the directory index, report index within the ECU, raw numbers and nested details. The 80-byte trailer is skipped.

OpeHis runs to ROB for each directory entry and uses the low bit of flag byte two. In GTSFileController, 0x100A4500 initializes the 0xFFFFFF13 tag and 0x1004 revision and calls 0x100A45E0. The writer at 0x100723B0 sets the same revision. Both report menus show up to 1,000 individual filters. The unfiltered view keeps the usual report limits.

To browse definitions for a specific vehicle profile without opening a recording, run the following from the repository root. This example selects Main Body on the North American 2023 Tundra HEV. Omit `--category 449` to list all modules in that profile.

```sh
python3 script/techstream-recordings.py "/path/to/Techstream-18.00.008-map.zip" --definitions 12481 --category 449
```

Each module lists operation factors, communication code candidates and behavior definitions from its own catalog file. These definitions do not establish vehicle fitment, an operation occurrence or a fault. Empty display IDs remain empty.

### Trouble codes and freeze frames

Each recording menu entry identifies the report kind, its position within that ECU and the ECU number. A report with no ordinary faults may still hold permanent codes, descriptors or summary data. Choose **Report details** to review stored occurrences, raw type and status values, permanent-code samples and additional lists. The CLI keeps the nested records in `fault_reports`. Report time is the saved clock.

- **Phase 4** keeps duplicate occurrences in file order. Enhanced shows Current and History from the first two stored status strings in the first collection. Generic uses strings one, three and four from the second collection for Current, Pending and Permanent. When only Generic has codes it opens first.
- **Phase 5** groups the Enhanced grid by unsigned packed code within one report. Confirmed, Pending and Test failed use diagnostic-type masks 2, 4 and 1. Repeated occurrences contribute marks to the same row. Count gives the number of occurrences. Use the filter to inspect each one. Raw status bits remain independent of the marks. The additional saved code list has no verified Generic mapping in this reader.
- **Predictive freeze frames** open separately even if an ordinary report has the same printed code. **All freeze frames** displays the occurrence and sample position, both starting at one, plus saved text, raw words and units. **Changed fields** keeps all samples of fields whose raw value or stored text differs within the same occurrence. A field with no samples displays “No sample”. A raw zero stays visible. The menu lists the first 1,000 occurrences individually. The full JSON retains variable fields, populated fixed slots, patterns and conversion metadata.

The optional catalog step uses the selected profile and a unique module match. Phase 4 uses section 5 and an exact printed-code match. Phase 5 and predictive observations use section 65 and require both the printed and packed values. Candidates remain separate from recorded names. The synthetic standalone reports have no completed vehicle selector. Catalog tests use a separate synthetic association with the Tundra HEV profile.

| Section | Verified layout in the local map | Remaining limits |
| --- | --- | --- |
| DTCMon to DTCP5 | 0xFFFFFF06, revision 0x100C. Event types 1 and 4 have different middle lists. | Other event types and earlier revisions need evidence. The 80-byte trailer is skipped. |
| DTCP5 to ATest | 0xFFFFFF26, revision 0x1027. The reader keeps all 15 auxiliary collections, settings and summaries. | Some unnamed members of the fault header are skipped. The meaning of several auxiliary numbers remains unknown. |
| PreFFD to OpeInope | 0xFFFFFF31, revision 0x1027. The predictive report has its own header and settings. | Timing, native graphs, detection position and conversion behavior need comparison with a real recording. |

Static inspection of GTSFileController confirmed the legacy writer's revision at 0x1005F29D, the ordinary call to 0x100621B0 at 0x10063BE4 and the predictive writer's call to 0x10058340 at 0x10075D29. The fault writer calls the field serializer at 0x10058C80 for variable and fixed entries. The map supplies the status and grid behavior. MacStream never asks the vehicle for these reports or clears any codes during import.

### Oscilloscope and fuel monitor

Select a recording to review its signals. The separate scope settings view lists saved channel ranges and the byte offsets and lengths of the layout, definitions and packet buffers. A settings-only capture remains available without inventing samples. The graph scales to the plotted data. When ticks repeat, the horizontal axis uses packet steps so that both observations remain selectable. The table retains each original tick. Scope channels use the recorded definitions. Vehicle Data List item numbers belong to a separate catalog.

**Fuel monitor series** shows the two stored arrays and their descriptors. A non-finite value is displayed as its original eight bytes in little-endian hex. The file evidence does not establish a unit or a distance and volume pairing for these arrays. MacStream leaves the values as recorded.

Static inspection of GTSFileController located the fuel writer at 0x10069FE0 and the 0x1021 revision at 0x1006A03E. The reader at 0x1009AF10 uses marker 0xFFFFFF11 and the same revision. The scope writer at 0x100752A0 sets revision 0x1027 at 0x100752FF.

### Behavior history and error reports

The recording menu separates vehicle-wide history from individual ECU visits. Flag byte 2 uses bit 0x80 for common and ECU sections and 0x40 for ECU sections alone. The viewer groups fields by occurrence and preserves repeated codes in file order. It does not infer elapsed time from a sample byte or link two records by matching their numbers.

**Attachment inventory** lists screenshots, three fixed slots, the VIM log and additional files. Names are display text only. Offsets are absolute byte positions in the original file. MacStream validates lengths and directory boundaries and omits payloads from JSON. **Report metadata** shows the recorded text separately. Names and text may contain private information. No redaction is performed.

The error writer at 0x10064750 sets revision 0x2009 at 0x100647B3. Import supports attachment mode zero. A 32-byte metadata region and the trailing 116 bytes remain uninterpreted.

### Command-line export

Run from the repository root with Go 1.23 or newer. Keep output private. Recordings can contain personal labels and marker notes.

```sh
go run ./cmd/macstream-tse "/path/to/event.tse"
```

To resolve catalog names, supply the matching local map ZIP or its extracted `catalog.sqlite`. This optional step needs Python 3 and temporary disk space for the database when using the ZIP.

```sh
go run ./cmd/macstream-tse "/path/to/event.tse" |
  python3 script/techstream-recordings.py "/path/to/Techstream-18.00.008-map.zip"
```

The command writes JSON to standard output. It reads an existing event without opening a diagnostic session. It does not alter the event or put a copy into Saved Data. The selector and module names describe the recording only. Raw values are separate from engineering units. Non-UTF-8 labels may lose characters. Catalog resolution requires a completed selector and an unambiguous region. Item 8500 can use three recorded references to find candidate fields in section 62. The Tundra example resolves to Engine row 39. Localized group aliases and unverified display kinds still need work.

## Verification

```sh
go test ./internal/tse
MACSTREAM_TECHSTREAM_MAP="/path/to/Techstream-18.00.008-map.zip" go test -count=1 -v -run TestLocalMap ./internal/tse ./cmd/macstream
```

The optional test checks the local 84-event corpus. No vendor data is bundled. Its evidence comes from synthetic files, the format notes and the separate expected JSON in that archive. The tests never execute scripts from the archive.

| Source in the map | Result | Limit |
| --- | --- | --- |
| `saved-time-stamps.md`, `synthetic-time-stamp.tse` | Two reports with separate clocks, systems, standard entries, Phase 5 faults and freeze-frame values. Tested malformed headers, inconsistent flags and truncated data separately. | Synthetic records only. Numeric time and distance fields remain uninterpreted. |
| `numeric-conversion-checks.csv`, `special-conversion-checks.csv`, saved display events | 432 standard scales, 72 light-sensor checks and seven synthetic events covering labels, thresholds, numeric formats and byte ordering. | Remaining special converters, local encodings and genuine events need verification. |
| `synthetic-snapshot-graph.json`, `synthetic-snapshot-table.txt` | Exact byte comparison, plus a two-column saved decimal export. | Single-system packet export. Native grouping and date localization remain open. |
| `stored-event-files.md`, `drive-recorder.md` | Directory revisions 0x102A–0x102C. The corpus yielded 97 Data List and six Drive Recorder captures. | Counts alone do not verify every sample. |
| `dual-data-list.md`, `tundra-dual-import-expected.json` | 20 dual captures. Compared every expected field on the Tundra HEV example, including two captures, four system positions, 12 definitions and 36 samples. | The selector, category, item and group index refer to this catalog version. |
| `saved-active-test-recordings.md`, `active-test-dual-recordings.md` | 13 single and three dual captures. Checked historical ownership, selection adjustment, 18 signal definitions and 54 raw values and times on the dual example. | Details inside grouped test parameters are skipped. There is no path here to issue commands. |
| `saved-can-bus.md`, `communication-malfunction.md` | Four scans in two files. Checked repeated membership and both display forms of U010187. | No live CAN status or timing inference. |
| `operation-history.md`, `synthetic-operation-history.tse` | Three reports on two ECUs, with twelve nested entries. Checked the Tundra HEV profile's 28 Main Body, 15 Smart Key and 10 Telematics factor definitions separately. | Occurrence-to-factor matching remains open. |
| `legacy-fault-reports.md`, `diagnostic-codes-and-freeze-frames.md`, `trouble-code-columns.md`, `predictive-freeze-frames.md` | Six mixed and standalone files hold six legacy, 16 Phase 5 and three predictive reports. Checked 2,048 combinations of type bytes and prior marks against the documented masks. | Offline synthetic examples. No live status or vehicle fitment inference. |
| `saved-oscilloscope.md`, `scope-sample-values.md` | Four captures including one settings-only capture. Checked four channels, repeated ticks and 10 range values. | Two range codes remain raw. Hardware calibration and sub-millisecond timing need measurements. |
| `fuel-consumption.md` | Three captures with monitor metadata and two series per capture. | Series roles, units and trip calculations need a reference recording. |
| `charging-history.md` | Two common reports and three ECU reports across 0372 and 0449. | Verify field identity and timing on real history. |
| `error-reports.md` | Two reports. Checked empty attachments, offsets, duplicate lengths and exclusion of file contents from JSON. | Other attachment modes and private text handling require separate verification. |
| Event coverage | 83 of 84 synthetic files open. 56 include recordings and 27 contain reports alone. The native viewer test traversed 213 menu pages and their available filters. | The directory example `synthetic-two-ecu.tse` has placeholder buffers and is rejected. These counts measure file coverage only. |
| `saved-health-checks.md`, `check_health_profile_import.py` | 16 reports in 15 events. Compared the two visits, Tundra ECU order, duplicate codes, two freeze-frame samples, both permanent descriptor widths and saved calibration results. | Synthetic data only. Catalog names require the optional database lookup. |

The parser limits input to 64 MiB, 4,096 systems, 65,536 definitions and one million sample slots. It preserves packet order and calculates elapsed milliseconds per system with unsigned 32-bit rollover. A position in a capture and a definition ordinal distinguish duplicate names and IDs. First matching help entries win, even for sentinel IDs. The optional lookup keeps conflicting field candidates.

## Application inventory

Numbers refer to the map's English contents entries unless marked JP. The last column records work that still requires independent comparison. Existing MacStream features are starting points for those checks.

| Entries | Workflow and MacStream starting point | Remaining checks |
| --- | --- | --- |
| 2–6, 31, 100–102 | Help, navigation, error handling, screen capture and status in AppKit | Trace per-screen routing, capture output and failure states. |
| 8–26 | User, region, language, units, interface and graph preferences in Settings | Compare profile persistence, defaults, hotkeys and snapshot parameters. |
| 27–29, 90–98, JP 32 | Updates, registration and protected key functions | Keep vendor licensing and security functions outside the implementation. Track update information separately. |
| 33–36 | Vehicle connection, ECU menu and live tabs in the profile worker | Compare regional selectors, VIM behavior, capability caching and module order. |
| 37–40, 78, 82–85, 87–88 | Generic diagnostics, fault states, storage and freeze frames | Compare per-module histories and permanent faults. No live clearing. |
| 41–49 | Lists, dual lists, capture, triggers, save and graphing | Playback, graph seeking, flags and snapshot text tested on synthetic files. Compare visibility, graph preferences, triggers and live recording. |
| 50–53, 55–56 | Fuel, recorded tests, monitors, utilities and customization | Compare supported menus and simulated replies per profile. A historical recording cannot verify control. |
| 57–65 | History, charging, recorder, Health Check, timestamps, calibration, CAN, communication faults and predictive codes | Decode each remaining event section independently. Compare saved reports to their referenced ECU and field rows. |
| 67–76 | Stored data, tree, management, merge, export, playback, compare, edit and append | Verify packet playback, units, duplicate labels, report comparison and edited file round trips. |
| 80 | Error report inventory and metadata | Compare additional attachment modes and verify redaction before sharing. |
| JP 59, 65, 78 | DST-i recording, scope integration and stored data | Compare saved scope playback with hardware timing and calibration. |

See [internal operation callers](techstream-callers.md) for the separate dispatch audit. Further evidence requires a verified Windows reference environment, real redacted event files, and profile-specific comparisons. Vehicle operations require separate authorization.
