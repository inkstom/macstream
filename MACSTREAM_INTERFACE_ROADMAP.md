# MacStream interface roadmap

MacStream should read like a shop tool: dense where data matters, calm everywhere else, and one click from any finding to the page that explains it. This plan covers interface work that isn't built yet. Vehicle coverage and programming verification stay in the [Tundra diagnostics roadmap](TUNDRA_DIAGNOSTICS_ROADMAP.md).

## In place

- **Catalog** pages through fields, settings and test definitions by profile and module. It never sends commands. **Modules** counts positive replies and short fields. The offline `--compare-captures` check uses the same module definitions.
- **Read Main Body** includes seven additional switch probes. **Change Setting** offers same-connection restore for three lighting preferences after a valid read. Offline tested only; switch meanings and changes still need physical confirmation.

- Sidebar navigation with **Home**, **Diagnostics** and **2023 Tundra** groups, ⌘1–⌘9 in the **Go** menu, and the page name in the window subtitle.
- **Home** shows the vehicle session, a health check summary (modules, modules with codes, trouble codes) and quick access to each page. **Run Health Check** opens **Trouble Codes** and scans.
- Toolbar search (⌘F) across pages, trouble codes from the last scan, vehicle options, 239 Signal Map records, all Catalog fields and Active Test descriptions, and 45 highlights. Every word must match. A result opens its page with the option selected or the list filtered.
- **Signal Map** lists every known record before the first read and has a filter field. Each module heading labels the **Value** and **Evidence** columns, and evidence chips share one fixed width.
- **Home** has an **ECU list** from the last scan: one row per module with **OK**, a code count, **NO RESPONSE** or **ERROR**.
- Search scopes `code:`, `did:` (or `id:`) and `module:`, plus **Recent Searches** in the search field menu. A search is saved there when you open one of its results.
- Cross-links: a Signal Map record opens its Catalog entry. A Catalog highlight opens its Signal Map record or Customize option. A Customize option opens its Catalog entry.
- A status bar shows session state, a busy spinner, the adapter and the VIN.
- **Search and Actions** (⌘K) adds commands to the search index: **Run Health Check**, **Read All Signal Map Records**, **Start Live Data**, **Read ECU Evidence**, **Copy Diagnostic Report** and **Try Demo**. ↑ and ↓ move through the results, and Return opens or runs the highlighted one.
- **Trouble Codes** explains each code's structure under the code: system, SAE generic or manufacturer specific, and the subsystem for P0 codes. UDS codes also show the failure type byte and ISO 14229 status bits. Per-code text is not shown, because we don't have a sourced list yet.
- **Signal Map** has a record inspector. The info button or a click on a row opens it, and it shows the current and captured values, decoded states, the WiCAN parameter that publishes the record to Home Assistant, the values from each read in this session and a link to the Catalog entry.
- **Customize** lists vehicle options in a source list that matches the sidebar.
- **Live Data** overlays up to four readings on one graph. The time axis is labeled with the time each sample arrived, and a legend gives each reading's current value with units, plus its min, max and average for the visible window. **Table** lists every chosen reading with the same statistics. **Items** chooses the readings and remembers the choice per VIN. **Freeze** holds the window on screen while sampling continues. **Record…** writes every sample to a timestamped CSV file in a folder you choose.
- Every health check, Signal Map read and ECU evidence run is saved to `~/Library/Application Support/MacStream/Sessions` with the VIN, adapter and time. **Saved Data** lists them newest first. Select one to see its rows, or ⌘-click a second session of the same kind to compare them: changed, new and gone rows are marked, and **Changes only** hides the rest. A **Share** menu (Copy Report, Copy for Public Issue, Export as PDF…, Export as CSV…) replaces the separate Copy buttons on Trouble Codes, Signal Map, ECU Evidence and Saved Data.
- **File > Select Vehicle** defaults to Standard OBD-II for an unfamiliar vehicle. The diagnostics worker controls which scans and model-specific actions are available. A matching VIN can restore a previously confirmed selection. Offline previews never select the next live profile. The demo retains the 2023 Tundra.
- **MacStream → Settings…** (⌘,) sets the default adapter, speed in km/h or mph, temperature in °C or °F, the Live Data refresh interval (0.5 to 5 s) and diagnostic logging. Units apply to the graph, table and recordings. Changing units ends a recording, so one file never mixes units. Logging writes each diagnostic request and reply to `~/Library/Logs/MacStream/Diagnostics.log`.
- A **Getting started** card on **Home** walks through choosing the adapter, checking it answers and reading the VIN, with each step marked from the live session. **Done** hides it, and **File → Connection Assistant** brings it back.

## Rules for new screens

- Read-only by default. Anything that writes to a module (clearing codes, active tests, customize, programming) gets a confirmation sheet. The sheet names the module, the value and the vehicle condition required (Park, engine off, ignition on). After the write, MacStream reads the value back.
- Every record shows its evidence level (**VERIFIED**, **PROBE** or unconfirmed). MacStream never presents a guess as a fact.
- Every identifier is a link. A DTC, DID, module or setting opens the page that owns it.
- Use native AppKit controls and SF Symbols. No custom chrome, gradients or cartoon icons.

## Phase 1: what's left

| Feature | Where | Notes |
| --- | --- | --- |
| Trouble code text | Trouble Codes | Generic SAE J2012 descriptions need a sourced, licensable list. Add Toyota-specific text only where we have a source. |
| Catalog inspector | Catalog | Skipped for now, because Catalog rows already show every field and link to their Signal Map record or Customize option. Revisit when Catalog entries carry evidence notes. |
| Home Assistant entity IDs | Signal Map | The inspector shows the WiCAN parameter name. Show the Home Assistant entity ID once it's confirmed from the HA instance. |

## Phase 2: Live Data that matches the reference

Done. See **Live Data** under In place.

## Phase 3: sessions and history

Done. See **Saved Data** under In place. **Edit → Move to Trash** (⌘⌫ while the list has focus) or the list's right-click menu moves sessions to the Trash, where Finder can put them back. Renaming isn't built; the file name is the time and kind.

## Phase 4: vehicle and app settings

Done. See **Select Vehicle**, **Settings** and **Getting started** under In place. Not built yet:

- Model and engine decode. They come from Toyota's VIN tables (positions 4–8), which we don't have a source for.
- Additional enhanced profiles. The optional **Toyota · Legacy UDS** scan uses four fixed address candidates, not a model-specific map.

## Adding a Toyota profile

Keep one app. Start with standard powertrain diagnostics and add only what the exact vehicle supports. The 2023 Tundra is the first enhanced profile and the regression case, not a fallback for other models.

1. Search [compatibility reports](https://github.com/inkstom/macstream/issues) for the same market, generation, model year, and powertrain. Add evidence to an existing report before starting a new one. Pick the next model with a repeatable read and an owner who can verify it. A RAV4 is a useful second case because it tests the assumptions of a truck-based implementation. Treat gasoline, hybrid, and plug-in variants separately.
2. Add a read-only profile with a stable identifier. Reuse the adapters, session handling, code readers, and graphing. Associate module addresses, field definitions, and conversions with the profile, not the brand. Keep tank size, injection formulas, and settings out of the shared defaults.
3. Distinguish **catalog only**, **vehicle replied**, and **physically verified** per feature. Validate a reading against an independent instrument or a controlled change. Add a redacted fixture and a regression test showing that an unrelated profile never sends its requests. Recheck Tundra behavior and standard-only fallback.
4. Publish the evidence and gaps in the support table. No profile inherits another model’s settings or Active Tests. Consider each write separately, only after a supported procedure, explicit confirmation, original-value capture, and a tested restore path exist.

The WiCAN-only reads (Main Body, Signal Map, Customize) are now logged too: each line holds the WiCAN command and the raw text the adapter printed.

## Phase 5: utilities (write paths, gated)

| Utility | Status |
| --- | --- |
| Clear trouble codes (mode 04 / UDS 0x14) | Done. **Clear Codes…** on Trouble Codes lists each module from the last scan that reported codes. The sheet explains what clearing erases and needs a Park, engine off, ignition on confirmation. MacStream then reads engine speed and stops if the engine is running. It clears each chosen module, scans again and reads readiness. The adapters admit only these two writes besides the reads. Not tried on the truck yet. |
| Readiness monitors (mode 01 PID 01) | Done. **Utilities** shows the check engine lamp, the emissions code count and each supported monitor as **COMPLETE** or **INCOMPLETE**. |
| CAN bus check | Done. **Utilities → Listen 10 Seconds** reads the WiCAN CAN monitor (`/ws/can` on the connected adapter's address) and lists frames, rate and changing bytes per ID. Nothing is sent on the bus. The demo uses simulated traffic. Not tried over Wi-Fi yet; the USB address was the only one tested before. |
| Active tests on the truck | Built. **Truck tests** offers 73 lamp, indicator and heater tests, and **Front blower** runs the A/C blower at a chosen level from 0 to 31. Each checks the truck is stopped, has a Stop button and ends after 15 seconds. Each still needs a first run on the truck with a person watching. |
| Identifier discovery | Built. **Utilities → Identifier discovery** sweeps service 0x22 over a hex range in one module and lists identifiers missing from the Techstream catalog, saved to Saved Data. Not run on the truck yet, so the read rate per second is unknown. |
| Battery and module voltage monitor | Done. Control module voltage (PID 0x42) is read on connecting, before each health check and code clear, and with every Live Data sample. It shows in the status bar and on **Utilities**, in orange below 12 V or above 15 V. |

## Polish to finish along the way

- Done: app icon (drawn by `script/make_icon.swift`) and **About MacStream**, with the build commit, Go version and the J2534 and Mini-VCI driver libraries MacStream would load.
- Done: the window size and position, sidebar width and last page come back at the next launch.
- Done: every page says what to connect and what it will show when there's no session.
- Light mode checked on Home, Trouble Codes, Live Data, Signal Map, ECU Evidence and Saved Data. The Live Data grid drew every line after the first in label gray; fixed. With Increase Contrast on, status chips get a border in their own color. The adapter pop-up, Live Data view switch and the Settings controls now have accessible names; sidebar rows, search results, Signal Map info buttons and icon links already had them. Still to do: a VoiceOver pass on every page, and checking Increase Contrast in the app.
