# MacStream interface roadmap

MacStream should read like a shop tool: dense where data matters, calm everywhere else, and one click from any finding to the page that explains it. This plan covers interface work that isn't built yet. Vehicle coverage and programming verification stay in the [Tundra diagnostics roadmap](TUNDRA_DIAGNOSTICS_ROADMAP.md).

## In place

- Sidebar navigation with **Home**, **Diagnostics** and **2023 Tundra** groups, ⌘1–⌘9 in the **Go** menu, and the page name in the window subtitle.
- **Home** shows the vehicle session, a health check summary (modules, modules with codes, trouble codes) and quick access to each page. **Run Health Check** opens **Trouble Codes** and scans.
- Toolbar search (⌘F) across pages, trouble codes from the last scan, vehicle options, 239 Signal Map records and 45 Catalog operations. Every word must match. A result opens its page with the option selected or the list filtered.
- **Signal Map** lists every known record before the first read and has a filter field. Each module heading labels the **Value** and **Evidence** columns, and evidence chips share one fixed width.
- **Home** has an **ECU list** from the last scan: one row per module with **OK**, a code count, **NO RESPONSE** or **ERROR**.
- Search scopes `code:`, `did:` (or `id:`) and `module:`, plus **Recent Searches** in the search field menu. A search is saved there when you open one of its results.
- Cross-links: a Signal Map record opens its Catalog entry. A Catalog entry opens its Signal Map record or Customize option. A Customize option opens its Catalog entry.
- A status bar shows session state, a busy spinner, the adapter and the VIN.
- **Search and Actions** (⌘K) adds commands to the search index: **Run Health Check**, **Read All Signal Map Records**, **Start Live Data**, **Read ECU Evidence**, **Copy Diagnostic Report** and **Try Demo**. ↑ and ↓ move through the results, and Return opens or runs the highlighted one.
- **Trouble Codes** explains each code's structure under the code: system, SAE generic or manufacturer specific, and the subsystem for P0 codes. UDS codes also show the failure type byte and ISO 14229 status bits. Per-code text is not shown, because we don't have a sourced list yet.
- **Signal Map** has a record inspector. The info button or a click on a row opens it, and it shows the current and captured values, decoded states, the WiCAN parameter that publishes the record to Home Assistant, the values from each read in this session and a link to the Catalog entry.
- **Customize** lists vehicle options in a source list that matches the sidebar.
- **Live Data** overlays up to four readings on one graph. The time axis is labeled with the time each sample arrived, and a legend gives each reading's current value with units, plus its min, max and average for the visible window. **Table** lists every chosen reading with the same statistics. **Items** chooses the readings and remembers the choice per VIN. **Freeze** holds the window on screen while sampling continues. **Record…** writes every sample to a timestamped CSV file in a folder you choose.
- Every health check, Signal Map read and ECU evidence run is saved to `~/Library/Application Support/MacStream/Sessions` with the VIN, adapter and time. **Saved Data** lists them newest first. Select one to see its rows, or ⌘-click a second session of the same kind to compare them: changed, new and gone rows are marked, and **Changes only** hides the rest. A **Share** menu (Copy Report, Export as PDF…, Export as CSV…) replaces the separate Copy buttons on Trouble Codes, Signal Map, ECU Evidence and Saved Data.
- **File → Select Vehicle…** shows what the VIN itself encodes (model year, manufacturer for Toyota WMIs, country and region, check digit) and asks whether this is the 2023 Tundra or another vehicle. The choice is kept per VIN. The **2023 Tundra** pages, their Quick Access buttons, Go menu items, search results and actions appear only for the Tundra. The demo is always the Tundra. A VIN that hasn't been chosen for asks once per run.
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

Done. See **Saved Data** under In place. Not built yet: deleting or renaming a saved session in the app. Remove files from the Sessions folder in Finder for now.

## Phase 4: vehicle and app settings

Done. See **Select Vehicle**, **Settings** and **Getting started** under In place. Not built yet:

- Model and engine decode. They come from Toyota's VIN tables (positions 4–8), which we don't have a source for.
- Per-vehicle module address profiles. **Another vehicle** uses the existing generic OBD-II and UDS module list.
- Logging of the WiCAN-only reads (Main Body, Signal Map, Customize), which call the adapter directly.

## Phase 5: utilities (write paths, gated)

| Utility | Gate |
| --- | --- |
| Clear trouble codes (mode 04 / UDS 0x14) | Confirmation sheet, engine off, rescan afterwards to show the result. |
| Readiness monitors (mode 01 PID 01) | Read-only. Can ship in phase 1 if the adapter allows. |
| CAN bus check | Read-only. Passive listen on WiCAN with a per-ID frame rate table. |
| Active tests on the truck | Each test is validated on the demo first, then once on the truck with a person watching. Each test has a stop button and a timeout. |
| Battery and module voltage monitor | Read-only. Shown in the status bar during long operations. |

## Polish to finish along the way

- App icon and About window with the build and driver versions.
- Check light mode, Increase Contrast and VoiceOver on every page. Sidebar rows and search results already have accessible names.
- Keep window size, sidebar width and the last page between launches.
- Show an empty state on every page that says what to connect and what the page will show.
