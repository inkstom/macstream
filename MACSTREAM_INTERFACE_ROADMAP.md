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

## Rules for new screens

- Read-only by default. Anything that writes to a module (clearing codes, active tests, customize, programming) gets a confirmation sheet. The sheet names the module, the value and the vehicle condition required (Park, engine off, ignition on). After the write, MacStream reads the value back.
- Every record shows its evidence level (**VERIFIED**, **PROBE** or unconfirmed). MacStream never presents a guess as a fact.
- Every identifier is a link. A DTC, DID, module or setting opens the page that owns it.
- Use native AppKit controls and SF Symbols. No custom chrome, gradients or cartoon icons.

## Phase 1: data already in hand

| Feature | Where | Notes |
| --- | --- | --- |
| Trouble code descriptions | Trouble Codes | Generic SAE J2012 descriptions for P, C, B and U codes, with an expandable row for status bits. Toyota-specific text only where we have a source. |
| Command palette | ⌘K | Same index as search, plus actions: **Run Health Check**, **Read All**, **Start Live Data**, **Copy Report**, **Try Demo**. |
| Record inspector | Right-hand pane on Signal Map and Catalog | DID, module, raw bytes, decoded states, evidence notes, and value history across reads in this session. |
| Home Assistant links | Signal Map, Catalog | Show each record's Home Assistant entity name next to the existing cross-links. |
| Customize option list | Customize | Replace the toggle buttons with a source list that matches the sidebar. |

## Phase 2: Live Data that matches the reference

- Overlay graph with up to four series, a shared time axis, units and a legend, plus a **Graph / Table** toggle.
- An **Items** picker to choose which PIDs to show. The choice is saved per vehicle.
- **Freeze** keeps the current window. **Record** writes timestamped CSV to a folder the user chooses.
- Min, max and average per series for the visible window.

## Phase 3: sessions and history

- Save scans, Signal Map reads and evidence runs to `~/Library/Application Support/MacStream` with the VIN and time.
- A **Saved Data** page lists past sessions. Pick any two to compare with the existing **Changes only** diff.
- Export a session as PDF (report layout) or CSV (raw rows). A **Share** menu replaces the separate Copy buttons.

## Phase 4: vehicle and app settings

- **Select Vehicle** sheet with VIN decode (model year, model, engine) and per-vehicle module address profiles. The Tundra pages appear only for a matching VIN.
- A **Settings** window (⌘,) for the default adapter, units (mi / km, °F / °C), Live Data refresh rate and diagnostic logging.
- A first-run connection assistant: pick an adapter, check reachability, then read the VIN.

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
