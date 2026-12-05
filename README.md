# MacStream

MacStream is a native macOS app for Toyota diagnostics and the Tundra's metal-key window-close setting. Go handles diagnostic requests and decoding. AppKit provides the interface. The app connects to WiCAN Pro v6 directly over the local network or to supported USB adapters through a native J2534 driver.

See the [interface roadmap](MACSTREAM_INTERFACE_ROADMAP.md) for planned screens and the [2023 Tundra diagnostics roadmap](TUNDRA_DIAGNOSTICS_ROADMAP.md) for the catalog, investigation priorities, and programming verification plan. The [Home Assistant project](TUNDRA_HOME_ASSISTANT.md) covers WiCAN setup and publishing.

## Open the app

Open `dist/MacStream.app`. The sidebar groups **Home**, **Diagnostics** (**Trouble Codes**, **Live Data**) and the **2023 Tundra** pages: **Data List**, **Active Tests**, **Customize**, **Signal Map**, **ECU Evidence** and **Catalog**. **Go** menu shortcuts ⌘1–⌘9 open them in that order. **Home** shows the vehicle session, a health check summary and quick access to each page. The toolbar search (⌘F) looks across pages, trouble codes from the last scan, vehicle options, Signal Map records and Catalog operations. Choosing a result opens its page with that item selected or filtered. Start a search with `code:`, `did:` or `module:` to search only that field, as in `did:0x101A` or `module:engine`. Searches that led to a result appear under **Recent Searches** in the search field menu. Record IDs link across pages: Signal Map rows open their Catalog entry, and Catalog entries open the matching Signal Map record or Customize option. After a health check, **Home** lists each module's result. For the settings workflow, choose **Try Demo**, then **Customize** in the sidebar, pick a vehicle option, choose a value, and click **Apply in Demo**. Applied values last for the current app run. **Live Data** graphs the measurements advertised by the ECU, including fuel level and module voltage when supported.

To rebuild on macOS with Go 1.23+ and the Xcode command-line tools, run `./script/build_and_run.sh`. The script builds and opens the app. `./script/build_and_run.sh --build-only` produces the app without launching it. `go test -race ./...` checks the protocol decoders and exercises both native J2534 interfaces with simulated drivers.

## Connect to a Toyota

### WiCAN Pro v6

Select **WiCAN Pro · Local network** in MacStream and enter the adapter's local hostname or IP address. The same hostname that opens the WiCAN dashboard on this Mac works over Wi-Fi. For WiCAN USB network mode, use `192.168.82.1` after setting **USB → Settings → Device → CDC-NCM** in WiCAN. [WiCAN USB documentation](https://docs.meatpi.com/wican-pro/connectivity/usb-accessories/)

**Connect** checks the adapter identity and firmware. With the truck parked and ignition on, **Scan Modules** reads the VIN and sends the limited diagnostic requests in the Toyota CAN profile. **Start Live Data** checks what the powertrain ECU advertises and graphs supported readings using WiCAN's AutoPID test endpoint. This path was verified over USB on the 2023 Tundra. The separate module scan uses WiCAN's UDS endpoint. [WiCAN HTTP documentation](https://docs.meatpi.com/wican-pro/reference/http-api/vehicle/)

On the 2023 Tundra, open **Data List → Read Main Body** for a snapshot of the four door-lock positions, the power rear glass, and the manual headlight switch. **Probe Openings** reads the raw door, hood, and tailgate states for validation. **Customize → Read Current Value** reads Main Body preferences. **ECU Evidence → Read Evidence** runs five read-only comparisons and can copy a diagnostic report. **Signal Map → Read All** reads the 239 Main Body and engine records that answered on this truck, using service `0x22` only. Readings are grouped by module. **VERIFIED** readings show their confirmed state, such as **Locked**. **PROBE** readings are under validation. Other rows answered on the truck, and their meaning is unconfirmed. Change one thing on the truck, choose **Read Again**, and turn on **Changes only** to see which records moved. See the [Home Assistant entity inventory](TUNDRA_HOME_ASSISTANT_ENTITIES.md) and [Techstream investigation](TUNDRA_TECHSTREAM_INVENTORY.md) for coverage and verification status.

To change **Window closing from the metal key**, put the truck in Park with the engine off and ignition on. In **Customize**, select that setting, click **Read Current Value**, choose **On** or **Off**, and click **Apply to Truck**. MacStream reads the setting back before reporting success. With the ignition off and the windows clear, turn and hold the metal key toward Lock in the driver's door to check the behavior. [2023 Tundra owner's manual](https://cdn.dealereprocess.org/cdn/servicemanuals/toyota/2023-tundra.pdf#page=162)

### Veepeak OBDCheck BLE (Bluetooth LE)

Select **Veepeak OBDCheck BLE · Bluetooth LE**. Leave the name field blank to pick the strongest nearby device named like Veepeak, OBD or ELM, or type part of its Bluetooth name. Don't pair it in System Settings, and close other OBD apps first, since it takes one connection at a time. macOS asks for Bluetooth permission on the first **Connect**. MacStream sets the adapter to ISO 15765-4 CAN at 500 kbit/s with headers on and reassembles multi-frame replies itself, so the VIN, **Scan Modules** and **Live Data** use the same requests as the USB drivers. Requests are limited to read services. The Tundra Main Body reads, Probe Openings and Customize stay WiCAN-only. [ELM327 command reference](https://www.elmelectronics.com/wp-content/uploads/2017/01/ELM327DS.pdf)

### Native USB J2534 drivers

| Interface | Native driver | Coverage |
| --- | --- | --- |
| Tactrix OpenPort 2.0 | `libj2534.dylib` | 11-bit ISO 15765 CAN at 500 kbit/s. Powertrain VIN, stored, pending and permanent codes, live OBD-II measurements, and UDS trouble-code requests to selected Toyota modules. |
| FTDI-based Mini-VCI | `libMVCI.dylib` | ISO 14230 K-line fast initialization for one physical ECU. Stored and pending OBD-II codes and live measurements depend on what that ECU supports. |

1. Connect the USB adapter and select its profile under **Vehicle interface**. The local build can find drivers in `dist/Drivers`, `/opt/homebrew/lib`, and `/usr/local/lib`. Use **Choose…** if your trusted driver is installed elsewhere.
2. For Mini-VCI, enter the **physical ECU address** in hex. `19` is the transmission ECU in libMVCI’s documented live example. Confirm the address for your vehicle. If exactly one `/dev/cu.usbserial-*` node is available, MacStream selects it automatically. [libMVCI live test](https://github.com/aselafernando/libMVCI/blob/bb2e4f7038b191c66abcea748e7c4201713bdbcf/test/mvci_test.c)
3. Turn the ignition on and select **Connect**. Then run **Scan Modules** or start **Live Data**. Scan results report each ECU’s outcome, including a missing response or rejected request. UDS codes are shown as raw three-byte identifiers with status values.

For a fresh checkout, build or install the driver matching your adapter. The driver ABIs used here are libMVCI’s 32-bit-word interface and openport-j2534’s native `unsigned long` interface. Each driver must match the app’s CPU architecture. The local OpenPort build links to Homebrew’s `libusb`. [libMVCI build instructions](https://github.com/aselafernando/libMVCI/tree/bb2e4f7038b191c66abcea748e7c4201713bdbcf), [openport-j2534 build instructions](https://github.com/bisak/openport-j2534/tree/343fc1b56691c7a28d098c065386459676ab68a0)

The CAN scan uses a fixed set of candidate addresses for the powertrain, ABS, SRS, hybrid controller, and combination meter. Toyota module addresses and diagnostic protocols vary by model and year. The Mini-VCI driver tested here implements K-line. CAN-equipped vehicles require a compatible CAN adapter and driver. Techstream’s model-specific databases, TIS integration, active tests, customization, and ECU programming are outside this build’s coverage. [Toyota module address evidence](https://github.com/commaai/opendbc/blob/master/opendbc/car/toyota/values.py), [Toyota TIS](https://www.techinfo.toyota.com/techInfoPortal/appmanager/t3/ti?_nfpb=true&_pageLabel=ti_whats_tis)

## Reverse-engineering findings

- REA identified one x86 Windows setup executable in the supplied ZIP. ZIP SHA-256 `a6a3b96a6c3dd00aceafa76c0ca6c680261d2d056714d2463885054fc79da9ce`. REA inventory `ev_1ad21e91fc6a72ee327b62b390067e35e67d58b545d94517c94c8adcbbcf7060` and installer overview `ev_ac4ee2d903834a050a28d0ad0da92d22d1d25e319683d37248a45d08f55c5f74`.
- Static extraction of the embedded InstallShield cabinets exposed `Techstream.exe`, `J2534Ctrl.dll`, `PassThruWrapNK.dll`, and a separate catalog of diagnostic `.ddb` files. The application’s PE import table names `DiagCommCtrlMain.dll` and `CommandAPI.dll`. Health Check and CAN Bus Check symbols appear in `Techstream.exe`. The adapter controller contains the Windows registry paths `PassThruSupport.04.04` and `PassThruSupport.05.00`. REA observed PassThru connect, read, write, filter, and IOCTL strings in the adapter wrapper under `ev_8148ae73d5ddadf0509373c7f545ac1180d65e62df9671c39d40d6329038efe9`.
- The native connection, module scan, and live graph are independently implemented using diagnostic standards and the published drivers. Toyota’s service bulletin identifies Health Check and Data List as distinct workflows. [Toyota T-SB-0040-16](https://static.nhtsa.gov/odi/tsbs/2020/MC-10177775-9999.pdf), [SAE J1979](https://saemobilus.sae.org/standards/j1979_202505-e-e-diagnostic-test-modes)
- The Windows installer and extracted application were inspected statically. Hopper timed out on the main executable, so the findings for that file use its PE imports and embedded symbols. The Mac build passed the demo walkthrough and ABI tests. Both upstream macOS drivers compiled and passed their hardware-free tests. The WiCAN Pro path has been verified over USB on the 2023 Tundra. The two native J2534 drivers have not yet been tested with a physical adapter.

The Tundra project plan, the decoded-signal dictionary and the raw CAN captures live in the separate tundra repository (private).
