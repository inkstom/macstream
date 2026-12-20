# Techstream 18.00.008: fourteen unverified callers

**No new caller for these IDs.** The offline map still ties 158 of 172 catalog operations to a feature or API. One stale selector table understates reachability, but the extra operation (20) already has a verified caller. Don't expose any of the fourteen as a callable MacStream feature on this evidence.

A caller needs a path from a feature or API to dispatch with the matching command objects, or a proven parent-to-child invocation. A class pair describes an internal exchange. An exported `Execute` implements a handler. Neither identifies who calls it. These IDs are not vehicle requests.

## Reproduce the audit

From the checkout root, with the private map available locally:

```sh
python3 script/techstream-callers.py Techstream-18.00.008-map
```

The standard-library script reads the map without running its code. It checks the 18.00.008 snapshot, reports candidate files for separate review and prints both class names, handler presence and North American Tundra lookup counts for every gap. The map is not part of the public checkout. The baseline was `a0f34e18d0e2d8df260393b2947ce824af088285`.

- `command-api-operation-paths.csv` gives 184 export/operation pairs covering 154 IDs. The pairs agree with the direct, wrapper and private-helper columns in `operation-api-coverage.csv`. `drive-recorder-child-operations.csv` adds 97, 98 and 101 under 88. `DiagApi.dll` adds 150. Its other mapped IDs, 56 and 10, already have API paths.
- Joining `main-selector-api-paths.csv` by exact export name raises the reachable set from **124 to 125** IDs. Selectors 20 and 559 reach `GetDiagCodeAPI`, and 521 reaches `GetDiagCodeCountHealthAPI`. Both exports have private-helper paths to 20 as well as the recorded 52. This is a possible branch, not evidence that a given session took it. The selector numbers themselves never substitute for operation IDs.
- `component-dependencies.csv` and `controller-client-imports.csv` agree on five dispatcher clients. Three import `CommandExecute` with 160 recorded call sites in `CommandAPI.dll`, 30 in `DiagApi.dll` and 5 in `MultiActTstCtrl.dll`. The other two, `Techstream.exe` and `TGD_API.dll`, import controller methods but not that entry point. The site list lacks argument identities. None of the dependency rows names any of the fourteen handler DLLs directly. The dispatcher can select one by catalog lookup.

## Per-operation evidence

Append `Snd` for the request and `Rcv` for the response to each class stem. The handler column gives the registered DLL stem. **Present** means the installer inventory records an `Execute` export. **Absent** means no matching payload in that inventory. The last column explains why the caller is still unknown.

| ID | Class stem | Handler | Evidence and gap |
|---:|---|---|---|
| 7 | `CCheckDatMonCommFrm` | `CheckDatMonCommFrm` present | Ordinary monitor check takes an ECU, ordered IDs and buffer size. The same handler serves 66 and 138. The traced grouped check uses 66. |
| 9 | `CStartDatMon` | `StartDatMon` present | Ordinary start takes ordered IDs. The handler also serves 56, 87 and 137. Even the single-ECU `DiagApi` case starts 56 and stops 10. |
| 40 | `CSetCarException` | `SetException` absent | One 16-bit field. Exception-list queries such as 39 do not establish a setter. Recorder table type 40 names a file record. |
| 47 | `CGetDiagDetailFrzFrmDat` | `GetDiagDetailFrzFrmDat` absent | One byte requests detailed freeze-frame records. Only Japan registers it, at category 5. Conversion into a stored ECU group proves a result format, not dispatch. |
| 53 | `CRepairGetEcuData` | `RepairGetEcuDataP4` absent | Ordered 16-bit IDs return the same record type as 47. The driver-door registration does not identify a requesting workflow or which readings it selects. |
| 58 | `CStartTesterPresent` | `StartTestPresent` present | The handler looks up the header ECU's bus and starts the session controller. Two receive paths call the controller directly, without proving a 58 dispatch. |
| 59 | `CStopTesterPresent` | `StopTestPresent` present | The handler stops the controller without an ECU or bus argument. Seven direct calls to stop do not prove a 59 dispatch. |
| 63 | `CGetShortCutList` | `GetShortCutList` absent | Header-only request returns ordered value/string pairs. No traced call passes a result into 64. |
| 64 | `CCheckConnectShortCut` | `CheckConnectShortCut` absent | A 16-bit value returns a version-2 ECU record. Operation 121 uses the same record class, not this request. |
| 67 | `CGetDiagModeList` | `GetDiagModeList` absent | The request adds a byte of unknown meaning. The response lists string/value records. Main Body and Smart Key registrations identify categories, not a screen. |
| 68 | `CChangeDiagMode` | `ChangeDiagModeP4` absent | Three fields (8, 16, 8 bits) and the same keys as 67. No verified transition from 67 or mapping to `ChangeCheckModeAPI` (24). |
| 114 | `CGetCurrentTimeInfo` | `GetCurTimeInfo_DT` absent | A byte requests versioned time data. Time Stamp uses 209. Absolute timestamp and condition history use 136 and 218. |
| 162 | `CGetActiveTestCustomListId` | `GetActCusId_DT` absent | A 16-bit input returns 8- and 16-bit fields. Custom-list information (128) and Active Test Data List (173) use different commands. |
| 171 | Unknown | `SelectCarId_DT` absent | No confirmed pair or `SelectCarId` export. Selection paths 69, 72, 74 and 125 have their own IDs. A computed ID remains possible. |

Sources: `unresolved-operation-callers.csv`, `unresolved-read-command-layouts.csv`, `diagnostic-operation-handlers.csv`, `remaining-caller-evidence.md`, `monitor-controller-selection.md`, `controller-lifecycle-calls.csv` and `time-stamp-operation-map.md`. The layouts and prior simulated checks describe application objects, not traffic observed in this audit.

For the 57 distinct categories across the three 2023 North American Tundra profiles, `tundra-open-operation-scope.csv` shows one exact match. Operation 53 matches category 124 and falls back to key 121 for the other 56. Operation 47 has no North American registration. The other twelve use fallback for all 57 categories. The lookup returns the first indexed row on a miss, even with a nonzero key. It cannot prove module support.

## What the available files rule out

The worktree and the 830-file map contained no additional Windows executable image or command trace identified by file type or name. All 37 `.bin` examples are synthetic. The 84 `.tse` files are 78 labeled synthetic examples and six Health Check fixtures (`health-check-field-candidates.md`). The five map files newer by modification time than `remaining-caller-evidence.md` were four notes and a utility-caption table. None supplies a new dispatch. No other installation or directory was in scope.

The following checks use the existing inventories, not a fresh analysis of vendor binaries:

- `executable-inventory.csv` lists 610 PE files and one older NE file. `command-library-import-kinds.csv` records 5,964 named command-library imports with no ordinal or delay imports. `remaining-command-imports.csv` identifies the known operation 150, not one of the gaps. The 16 references across 200 constructor addresses in `unresolved-command-class-references.csv` all match default-argument wrappers in `unresolved-constructor-wrappers.csv`.
- `generic-command-constructor-usage.csv` records IDs of zero or 135, a copied ID and a file table type. The 108 cases in `adapter-operation-id-checks.csv` distinguish nine overlapping adapter selectors from command-object IDs. Neither table binds a caller to a missing operation.
- `nested-setup-binary-checks.csv` adds 39 entries (31 distinct binaries) without a matching diagnostic dependency or literal. The earlier maintenance extraction stopped after 27 of 1,800 files because the next cabinet volume was missing. A directory listing is not a check of the remaining code.

To close a gap, the missing evidence is an offline call path or command trace that binds the initiating component to the request and response at dispatch. A separately supplied client, indirect call or runtime assignment could do this. For 171 the command identity also needs confirmation. A missing handler alone cannot disprove a caller: 69, 74 and 84 have traced API paths despite absent handlers (`missing-handler-command-types.csv`).
