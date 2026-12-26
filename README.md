# MacStream

MacStream is a native macOS diagnostic app for Toyota vehicles. Read powertrain trouble codes, graph live data, and compare saved sessions. Connect over WiCAN Pro, Bluetooth LE, or a supported J2534 driver. The app uses Go and AppKit.

Before making changes, read [Contributing to MacStream](CONTRIBUTING.md), including the [AI contribution rules](CONTRIBUTING.md#using-ai-tools).

## Choose a vehicle profile

Start with **Toyota · Standard OBD-II**. The vehicle, market, powertrain, and adapter determine which readings are available. MacStream does not have enhanced diagnostics for every Toyota.

| Profile | What it checks | When to use it |
| --- | --- | --- |
| Toyota · Standard OBD-II | Powertrain codes and supported live data. No fixed body or chassis addresses. | Default for a new connection. Start here for an unlisted Toyota. |
| Toyota · Legacy UDS | Adds the original fixed CAN addresses for ABS, airbag, hybrid control, and the combination meter. | Only if those addresses match your vehicle. An address is not proof of module identity. |
| 2023 Toyota Tundra | Adds the Tundra catalog, module reads, settings, and selected Active Tests. Enhanced vehicle access needs WiCAN. | The reference vehicle is a North American 2023 Tundra Limited, non-hybrid. Catalog entries for other variants are not physical verification. |

After connecting, pause Live Data and open **File > Select Vehicle**. Choose **Read VIN** if available, then confirm the profile. MacStream remembers a choice locally for that VIN when the check digit matches. It never selects a Tundra from a VIN prefix. Without a VIN, the choice expires when the VIN arrives or you disconnect. An offline preview does not carry over to a connection. **Try Demo** simulates the Tundra.

Changing profiles clears the current scan, trip, and temporary setting baselines. Restore any test changes first. Saved files remain on disk.

**Help add your Toyota:** [report compatibility](https://github.com/inkstom/macstream/issues/new?template=toyota-compatibility.yml) with the model year, market, powertrain, adapter, and observations. Paste the health check from **Saved Data > Share > Copy for Public Issue**, not raw logs. A coding agent can walk you through it with [this prompt](prompts/test-my-toyota.md). See [how we add enhanced profiles](MACSTREAM_INTERFACE_ROADMAP.md#adding-a-toyota-profile).

See the [interface roadmap](MACSTREAM_INTERFACE_ROADMAP.md) for planned screens and the [2023 Tundra diagnostics roadmap](TUNDRA_DIAGNOSTICS_ROADMAP.md) for the catalog, investigation priorities, and programming verification plan. The [Home Assistant project](TUNDRA_HOME_ASSISTANT.md) covers WiCAN setup and publishing.

## Open the app

Open `dist/MacStream.app`. The sidebar shows **Home**, **Trouble Codes**, **Live Data**, **Saved Data**, and **Utilities**. Only the Tundra profile adds these pages: **Data List**, **Active Tests**, **Customize**, **Signal Map**, **ECU Evidence**, **Catalog** and **Modules**. The **Go** menu lists shortcuts for visible pages. **Home** shows the vehicle session, a health check summary and quick access to each page.

The toolbar search (⌘F) looks across pages, trouble codes from the last scan, vehicle options, Signal Map records and Catalog operations. Choosing a result opens its page with that item selected or filtered. Start a search with `code:`, `did:` or `module:` to search only that field, as in `did:0x101A` or `module:engine`. Searches that led to a result appear under **Recent Searches** in the search field menu. **Go → Search and Actions…** (⌘K) also lists commands such as **Run Health Check**, **Read All Signal Map Records**, **Copy Diagnostic Report** and **Try Demo**. Use ↑ and ↓ to move through the results, and Return to open or run one. **Trouble Codes** shows each code's structure under it: system, SAE generic or manufacturer specific, the P0 subsystem and, for UDS codes, the failure type and status bits. These come from the code format, not a description of the fault.

On **Signal Map**, the info button or a click on a row opens the record inspector: current and captured values, decoded states, the WiCAN parameter that publishes the record to Home Assistant, the values from each read in this session and a link to the Catalog entry. Catalog highlights open the matching Signal Map record or Customize option. After a health check, **Home** lists each module's result. For the settings workflow, choose **Try Demo**, then **Customize** in the sidebar, pick a vehicle option from the list, choose a value, and click **Apply in Demo**. Applied values last for the current app run.

Each health check, Signal Map read and ECU evidence run is saved to `~/Library/Application Support/MacStream/Sessions`. **Saved Data** lists them. Select one to see it, or ⌘-click a second of the same kind to compare them, with **Changes only** to hide unchanged rows. Use **Share** on Trouble Codes, Signal Map, ECU Evidence or Saved Data to copy the report or export it as PDF or CSV. **Copy for Public Issue** copies the same report with the VIN cut to its first 11 characters (and removed from any reading that repeats it), the session name dropped and the time cut to the date. **Live Data** graphs the measurements advertised by the ECU, including fuel level and module voltage when supported. **Graph** overlays up to four readings, each scaled to its own range, with a legend that shows current value, min, max and average. **Table** lists every reading. Use **Items** to choose readings for this vehicle, **Freeze** to hold the window while sampling continues, and **Record…** to write each sample to a CSV file in a folder you pick.

**MacStream → Settings…** (⌘,) sets the default adapter, km/h or mph, °C or °F, how often Live Data samples, and diagnostic logging to `~/Library/Logs/MacStream/Diagnostics.log`, which also covers the WiCAN Main Body, Signal Map and Customize reads. On first launch a **Getting started** card on **Home** walks through choosing the adapter, connecting and reading the VIN. **File → Connection Assistant** shows it again. **Utilities** reads the emissions readiness monitors and the check engine lamp, shows the control module supply voltage (also in the status bar), and on WiCAN listens to the CAN bus for 10 seconds to list each ID's frame rate and which bytes changed, without sending anything.

In the Tundra profile, **Identifier discovery** on **Utilities** reads every identifier in a hex range (up to 4096 per run) from one module with service `0x22` only and lists the ones that exist but aren't in the Techstream catalog: those that answered, and those refused for security access, session or vehicle state. Silence and "not supported" (NRC `0x11` or `0x31`) are left out, and a run stops after 20 identifiers in a row get no reply. **Stop** ends a run early. Each run is saved to **Saved Data** with every identifier that exists, catalog ones included. Modules other than Main Body, Engine and Air Conditioner need a **Modules** read first so MacStream knows their address. The classification follows CANExplorer's UDS scan (MIT).

MacStream sends anonymous usage statistics to a self-hosted [Umami](https://umami.is/docs) server at `telemetry.n8ce.com`, run by n8ce, LLC, the company of MacStream's author, Thomas Inks: the pages you open, the actions you run, the adapter type, the vehicle profile, and the app and macOS versions. It never sends VINs, readings, addresses, file names or saved data, and stores no install ID. Turn it off in **MacStream → Settings…** under **Usage statistics**. If MacStream crashes, the Go runtime writes the error to `~/Library/Logs/MacStream/Crash.log`. On the next launch MacStream offers to open a GitHub issue with the report filled in and any VIN removed. Nothing is sent until you submit the issue yourself.

On **Saved Data**, **Edit → Move to Trash** (⌘⌫ with the list focused) moves the selected sessions to the Trash. MacStream reopens on the last page you used, at the same window size. **About MacStream** shows the build and the USB driver libraries it found. **Clear Codes…** on **Trouble Codes** erases codes in the modules you tick after you confirm the vehicle is in Park with the engine off and ignition on. MacStream checks engine speed first, then scans again so you see what came back.

To rebuild on macOS with Go 1.23+ and the Xcode command-line tools, run `./script/build_and_run.sh`. The script builds and opens the app. `./script/build_and_run.sh --build-only` produces the app without launching it. `./script/check.sh` runs every check a pull request needs: the privacy scan, `gofmt`, `go vet`, `go test -race` (protocol decoders and both native J2534 interfaces with simulated drivers) and the build.

## Connect to a Toyota

### WiCAN Pro v6

Select **WiCAN Pro · Local network** in MacStream and enter the adapter's local hostname or IP address. The same hostname that opens the WiCAN dashboard on this Mac works over Wi-Fi. For WiCAN USB network mode, use `192.168.82.1` after setting **USB → Settings → Device → CDC-NCM** in WiCAN. [WiCAN USB documentation](https://docs.meatpi.com/wican-pro/connectivity/usb-accessories/)

**Connect** checks the adapter identity and firmware. With the vehicle parked and ignition on, **Scan Powertrain** checks standard codes. Read the VIN and select a matching profile before an enhanced scan. **Start Live Data** checks what the powertrain ECU advertises and graphs supported readings using WiCAN's AutoPID test endpoint. This path was verified over USB on the 2023 Tundra. The separate module scan uses WiCAN's UDS endpoint. [WiCAN HTTP documentation](https://docs.meatpi.com/wican-pro/reference/http-api/vehicle/)

On the 2023 Tundra, open **Data List → Read Main Body** for a snapshot of the four door-lock positions, the power rear glass, the manual headlight switch and seven mirror, cargo light and illumination switch inputs. **Probe Openings** reads the raw door, hood, and tailgate states for validation. **Customize → Read Current Value** reads Main Body preferences. **ECU Evidence → Read Evidence** runs five read-only comparisons and can copy a diagnostic report. **Signal Map → Read All** reads the 239 Main Body and engine records that answered on this truck, using service `0x22` only. Readings are grouped by module. **VERIFIED** readings show their confirmed state, such as **Locked**. **PROBE** readings are under validation. Other rows answered on the truck, and their meaning is unconfirmed. Change one thing on the truck, choose **Read Again**, and turn on **Changes only** to see which records moved. See the [Home Assistant entity inventory](TUNDRA_HOME_ASSISTANT_ENTITIES.md) and [Techstream investigation](TUNDRA_TECHSTREAM_INVENTORY.md) for coverage and verification status.

To change **Window closing from the metal key**, put the truck in Park with the engine off and ignition on. In **Customize**, select that setting, click **Read Current Value**, choose **On** or **Off**, and click **Apply to Truck**. MacStream reads the setting back before reporting success. With the ignition off and the windows clear, turn and hold the metal key toward Lock in the driver's door to check the behavior. [2023 Tundra owner's manual](https://cdn.dealereprocess.org/cdn/servicemanuals/toyota/2023-tundra.pdf#page=162)

### Veepeak OBDCheck BLE (Bluetooth LE)

Select **Veepeak OBDCheck BLE · Bluetooth LE**. Leave the name field blank to pick the strongest nearby device named like Veepeak, OBD or ELM, or type part of its Bluetooth name. Don't pair it in System Settings, and close other OBD apps first, since it takes one connection at a time. macOS asks for Bluetooth permission on the first **Connect**. MacStream sets the adapter to ISO 15765-4 CAN at 500 kbit/s with headers on and reassembles multi-frame replies itself, so the VIN, trouble codes, and **Live Data** use the same requests as the USB drivers. Requests are limited to read services, plus clearing trouble codes after the confirmation sheet. The Tundra Main Body reads, Probe Openings and Customize stay WiCAN-only. [ELM327 command reference](https://www.elmelectronics.com/wp-content/uploads/2017/01/ELM327DS.pdf)

### Native USB J2534 drivers

| Interface | Native driver | Coverage |
| --- | --- | --- |
| Tactrix OpenPort 2.0 | `libj2534.dylib` | 11-bit ISO 15765 CAN at 500 kbit/s. Powertrain VIN, stored, pending and permanent codes, live OBD-II measurements, and UDS trouble-code requests to selected Toyota modules. |
| FTDI-based Mini-VCI | `libMVCI.dylib` | ISO 14230 K-line fast initialization for one physical ECU. Stored and pending OBD-II codes and live measurements depend on what that ECU supports. |

1. Connect the USB adapter and select its profile under **Vehicle interface**. The local build can find drivers in `dist/Drivers`, `/opt/homebrew/lib`, and `/usr/local/lib`. Use **Choose…** if your trusted driver is installed elsewhere.
2. For Mini-VCI, enter the **physical ECU address** in hex. `19` is the transmission ECU in libMVCI’s documented live example. Confirm the address for your vehicle. If exactly one `/dev/cu.usbserial-*` node is available, MacStream selects it automatically. [libMVCI live test](https://github.com/aselafernando/libMVCI/blob/bb2e4f7038b191c66abcea748e7c4201713bdbcf/test/mvci_test.c)
3. Turn the ignition on and select **Connect**. Then run **Scan Powertrain** or start **Live Data**. Scan results report each ECU’s outcome, including a missing response or rejected request. UDS codes are shown as raw three-byte identifiers with status values.

For a fresh checkout, build or install the driver matching your adapter. The driver ABIs used here are libMVCI’s 32-bit-word interface and openport-j2534’s native `unsigned long` interface. Each driver must match the app’s CPU architecture. The local OpenPort build links to Homebrew’s `libusb`. [libMVCI build instructions](https://github.com/aselafernando/libMVCI/tree/bb2e4f7038b191c66abcea748e7c4201713bdbcf), [openport-j2534 build instructions](https://github.com/bisak/openport-j2534/tree/343fc1b56691c7a28d098c065386459676ab68a0)

The CAN scan uses a fixed set of candidate addresses for the powertrain, ABS, SRS, hybrid controller, and combination meter. Toyota module addresses and diagnostic protocols vary by model and year. The Mini-VCI driver tested here implements K-line. CAN-equipped vehicles require a compatible CAN adapter and driver. Techstream’s model-specific databases, TIS integration, active tests, customization, and ECU programming are outside this build’s coverage. [Toyota module address evidence](https://github.com/commaai/opendbc/blob/master/opendbc/car/toyota/values.py), [Toyota TIS](https://www.techinfo.toyota.com/techInfoPortal/appmanager/t3/ti?_nfpb=true&_pageLabel=ti_whats_tis)

## Compare the Tundra catalog with the truck

**Catalog** searches all 14,150 field definitions in 57 modules across the three North American 2023 profiles. Filter by profile and module. **Customize** narrows that list to 429 fields with setting groups. **Active Tests** lists 919 test descriptions for reference only. **Highlights** keeps the original 45 investigations. Module membership does not prove that the truck implements every field or test.

In **Modules**, filter a group and choose **Read**. MacStream counts identifiers that returned data once each and flags fields that need more bytes than the reply contains. Demo uses saved samples, not a live vehicle.

For existing module dumps, run the built app offline from this checkout:

```sh
dist/MacStream.app/Contents/MacOS/MacStream --compare-captures /path/to/dumps/*.json > comparison.json
```

Each input needs `addr`, `ddb` and `reads` keyed by four hex digits. A read has `status` (`ok`, `noreply` or `nrc` plus two hex digits) and hex `data` on success. The address and database must identify one module with a known route. The output keeps each dump separate, without raw values. `Counts` groups identifiers by outcome. Under `Records`, look up the category and a zero-based field index in Catalog (for example `[449:F8]`). `Fits` means the bits were present, `Short` means too few bytes and `Unknown` means no usable layout. None establishes physical behavior.

**Lighting preferences:** see [truck validation and restore](TUNDRA_DIAGNOSTICS_ROADMAP.md#lighting-and-switch-validation) before changing anything. The original value is kept for the current connection only.

## Reverse-engineering findings

Use **Saved Data → Open .tse…** to review Health Checks, Time Stamp reports, CAN Bus Checks, communication faults and Operation History. The report filter narrows a saved scan to a bus group, reporting system or operation group.

The same menu opens saved oscilloscope traces, channel settings, fuel monitor series and behavior histories. Select individual scope packets even when their timestamps match. Error reports list attachments by name, offset and size. MacStream leaves the attachments in the recording. Report text and file names can contain private information.

For saved trouble codes, choose an ECU and visit. Phase 4 offers Enhanced and Generic lists. Phase 5 shows status marks and lets you inspect freeze frames for each occurrence. Predictive reports appear separately. Choose **Changed fields** to compare samples within each field.

You can also play back Data List, Drive Recorder and historical Active Test recordings. Select a signal to graph it, click the graph to seek, or select numeric rows from one ECU and choose **Export Snapshot…**. The [offline recording guide](research/techstream-workflows.md) covers supported values, report details, command-line export and the evidence for each area of the app.

[Audit of 14 unresolved Techstream operation callers](research/techstream-callers.md)

- REA identified one x86 Windows setup executable in the supplied ZIP. ZIP SHA-256 `a6a3b96a6c3dd00aceafa76c0ca6c680261d2d056714d2463885054fc79da9ce`. REA inventory `ev_1ad21e91fc6a72ee327b62b390067e35e67d58b545d94517c94c8adcbbcf7060` and installer overview `ev_ac4ee2d903834a050a28d0ad0da92d22d1d25e319683d37248a45d08f55c5f74`.
- Static extraction of the embedded InstallShield cabinets exposed `Techstream.exe`, `J2534Ctrl.dll`, `PassThruWrapNK.dll`, and a separate catalog of diagnostic `.ddb` files. The application’s PE import table names `DiagCommCtrlMain.dll` and `CommandAPI.dll`. Health Check and CAN Bus Check symbols appear in `Techstream.exe`. The adapter controller contains the Windows registry paths `PassThruSupport.04.04` and `PassThruSupport.05.00`. REA observed PassThru connect, read, write, filter, and IOCTL strings in the adapter wrapper under `ev_8148ae73d5ddadf0509373c7f545ac1180d65e62df9671c39d40d6329038efe9`.
- The native connection, module scan, and live graph are independently implemented using diagnostic standards and the published drivers. Toyota’s service bulletin identifies Health Check and Data List as distinct workflows. [Toyota T-SB-0040-16](https://static.nhtsa.gov/odi/tsbs/2020/MC-10177775-9999.pdf), [SAE J1979](https://saemobilus.sae.org/standards/j1979_202505-e-e-diagnostic-test-modes)
- The Windows installer and extracted application were inspected statically. Hopper timed out on the main executable, so the findings for that file use its PE imports and embedded symbols. The Mac build passed the demo walkthrough and ABI tests. Both upstream macOS drivers compiled and passed their hardware-free tests. The WiCAN Pro path has been verified over USB on the 2023 Tundra. The two native J2534 drivers have not yet been tested with a physical adapter.

The Tundra project plan, the decoded-signal dictionary and the raw CAN captures live in the separate tundra repository (private).

## License

MacStream's code and docs are under the [Apache License 2.0](LICENSE). That doesn't cover the Toyota catalog data extracted into `Techstream-18.00.008-map/`, and Toyota's Techstream software isn't included or licensed here.
