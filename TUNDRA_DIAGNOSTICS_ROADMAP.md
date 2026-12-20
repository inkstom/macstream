# 2023 Tundra diagnostics roadmap

Use **Catalog** for the complete module field list. Select **Highlights** to search the [prioritized entries](cmd/macstream/tundra_catalog.json) by system, label, operation, or identifier. The [Home Assistant inventory](TUNDRA_HOME_ASSISTANT_ENTITIES.md) tracks entity types and vehicle validation.

| Order | What to validate | Evidence and observable check |
| --- | --- | --- |
| USB baseline | Five standard powertrain signals, four door-lock positions, rear glass, headlight switch | Prior USB results cover the driver lock in both directions, rear glass closed/open/closed, and the switch in OFF/manual HEAD. Confirm both positions on each of the other three locks before using an all-locked entity. |
| First | Four door contacts, hood, tailgate contact and tailgate lock | MacStream **Probe Openings** reads seven Main Body IDs. Change one physical state at a time and return it to its starting state. Compare returned values and verify that the other entries stay stable. |
| First | Vehicle awake, module supply voltage, fuel level, ignition/engine state, parked availability | Live Data offers fuel level and control module voltage when the powertrain ECU advertises them. Verify units and sleep behavior. If fitted, qualify hybrid READY separately from engine running. |
| First | Cabin lamp Active Test and interior lights on unlock | These are the first reversible control and preference candidates. Verify the fitted ECU, the lamp's physical response and release, and the preference through an OEM-supported before/after check. |
| Next | Tire pressure, HVAC, defogger and seat heating | Check per-wheel assignment and pressure units. In HVAC, distinguish the requested setting, sensor reading and physical output. The rear defogger has an input, output and measured-current group under one identifier. |
| Next | Camera health, parking state, exterior lamps, belt and occupancy status | Check fitted options and distinguish a switch or request from confirmed output. Camera health data can feed Home Assistant while video recording follows the separate factory video path. |
| Then | Side-window position, moonroof, sunshade, additional comfort settings | Door motor window-position labels appear in freeze-frame records. Find a live source before exposing position. Validate each new preference as an independent setting, including profile scope and a reversible baseline. |

## Lighting and switch validation

The December 4 dumps returned data for all seven new switch inputs, cabin lights on unlock (`0x221B`) and clearance lights on unlock (`0x2275`). Extended headlight duration (`0x2276`) returned NRC 31. Do not treat it as supported. The restore workflow was exercised with a simulated adapter, not on the truck.

1. Park, set the parking brake and use an exclusive WiCAN connection. With ignition on, use **Data List**, **Read Main Body**. Record the baseline. Change one switch at a time (mirror fold, auto, right and left select, cargo light, cargo auto and illumination), read again, reset and reread. Distinguish a momentary switch from the output it controls.
2. For a reversible check, use cabin lights on unlock only if the truck exposes that setting and the factory value agrees. Engine off, ignition on, adequate battery voltage, roof switch in DOOR. In **Modules**, select **Main Body**, **Customize: Illuminated Entry**, filter `0x221B`, read and select the row. Record the original separately before confirming **Change Setting**. The other two preferences are in **Customize: Light Control**. A rejected or ambiguous read is a stop condition.
3. Compare readback and actual behavior, then reopen **Change Setting** and choose **Restore** with the original value. Restore is manual. Disconnecting clears the baseline, not the setting. If disconnected, check the saved original against a fresh read and use the OEM menu to restore it. Never retry an uncertain change blindly. Verify the restored value again after reconnecting.

## What the extractor can enumerate

Techstream 18.00.008 North American ECU databases contain tables for supported IDs, field descriptions, Active Test definitions and display records. The offline coverage scan found **130 compatible catalog files, 23,934 type-62 field rows, and 1,113 joined Active Test description rows**. Those counts span shared Toyota variants. The Main Body file has 848 field rows and 116 distinct joined Active Test IDs. The Climate file has 378 field rows and 89 test IDs. The Instrument Cluster file has 567 field rows and 369 test descriptions under 42 IDs.

- **Data List.** Phase 5 field rows include the DID, bit range, label index, raw range, and flags. Several fields can share a DID. Use ECU family, route and record layout together. The type-61 support list is a useful cross-check. Some type-62 records represent other functions.
- **Active Test.** Match type-67 definitions to type-68 descriptions by ID. Preserve multiple descriptions and selectors under the same ID. The Main Body data-ID path resolves separate adjustment and return-control templates. Other functions use the routine path. Supported length and the correct ECU variant still matter when assembling a physical test.
- **Customize.** Combine the catalog, vehicle-specific Toyota service procedure and native read/write path. The Phase 5 setter reads, prepares the new value, writes, and reads again. A vendor menu label provides the intended behavior. The selected ECU and its verified record layout establish what can be changed.

Reproduce coverage against the extracted directory that contains `m_english.ddb`, `toyota.ddb` and the ECU files.

```sh
node script/techstream-catalog.cjs "$DDB_DIR" --coverage
node script/techstream-catalog.cjs "$DDB_DIR" jbunity_p5.ddb --enumerate
node script/techstream-catalog.cjs "$DDB_DIR" a_c_p5.ddb --enumerate
node script/techstream-catalog.cjs "$DDB_DIR" --main-body-templates
```

Enumeration currently covers Phase 5 field and joined Active Test layouts. The next parser targets are routine-specific tables, legacy Phase 4 field layouts, value tables and the model-to-ECU mappings. [Native code evidence and known identifiers](TUNDRA_TECHSTREAM_INVENTORY.md)

## Prior art and what it establishes

| Source | What to reuse |
| --- | --- |
| [Kaikozlov Techstream DDB pipeline](https://github.com/kaikozlov/ghidra_rh850/blob/main/docs/tooling/techstream-ddb-pipeline.md) | Independent parsing, LZSS and string resolution, and mapping table semantics from native factory classes. It covers different Techstream builds, so compare results with our 18.00.008 source. |
| [Carista third-generation Tundra coverage](https://shop.carista.com/apps/supported-cars/toyota/tundra/3rd-gen) | Evidence that commercial tools expose supported preferences on this generation, including lighting, mirror behavior and lane-change flash count. The feature page describes options and fitment. It does not publish the transactions. |
| [Toyota 2023 multimedia manual](https://assets.sia.toyota.com/publications/en/omnav-s/OM0C054U/pdf/OM0C054U.pdf) and [Toyota lighting Customize procedure](https://lemon-manuals.la/Toyota/2024/Tundra%20SR%2C%204D%20Pickup%20Extra%20Cab%2C%20RWD/Repair%20and%20Diagnosis%20%28Single%20Page%29/Accessories%20%26%20Equipment/Interior%2FIllumination%20Lights/Lighting%20System%20%28Int%29%20-%20Diagnostics%20%26%20Circuit%20Tests%20%281%20Of%202%29/Lighting%20System/Customize%20Parameters%20%5B05%2F2022%20-%2008%2F2023%5D/Procedure/) | Supported OEM menus and expected behavior. Check the service procedure against the truck build date and equipment. |
| [OBDb](https://github.com/obdb/), [python-OBD](https://github.com/brendan-w/python-OBD/blob/master/docs/Command%20Tables.md), and [comma.ai opendbc](https://github.com/commaai/opendbc) | Cross-check standard decoders and find candidate vehicle signals or ECU identifiers. Coverage varies by model and purpose. |
| [MeatPi WiCAN vehicle API](https://docs.meatpi.com/wican-pro/reference/http-api/vehicle/) | Adapter read, transaction and bus-ownership behavior. Check the installed firmware version before relying on the current documentation. |

The searched projects provide useful parsers, read definitions and OEM examples. I found no public, independently verified end-to-end path that writes this particular preference on the 2023 Limited through WiCAN.

## Qualifying the first programming change

1. Identify the Main Body variant and the preference through the supported OEM path. Record the original value and scope, including whether a driver profile owns it. In **ECU Evidence**, read the five Main Body records and copy the comparison. A successful read establishes the returned data and length. Variant selection and control support need their own evidence.
2. On a parked truck under the OEM procedure's voltage and ignition conditions, qualify a single reversible setting change. Use an exclusive diagnostic connection so Home Assistant polling cannot interleave. Require a supported response and record the request, response and resulting value.
3. Read the value immediately, then again after reconnecting. Confirm the physical behavior and restore the recorded baseline. A mismatch, loss of communication, or declined request leaves the outcome unconfirmed and calls for checking the current value before retrying.
4. For the timed lamp Active Test, verify start, explicit stop and automatic return to normal separately. Keep service controls in MacStream and publish independently verified state to Home Assistant.

MacStream exercises the lamp timer and the 0–31 front-blower slider in Demo. On WiCAN, the same slider sets the level for a 15-second blower Active Test on the truck. **Customize** has selectable values and an explicit Demo apply step. The WiCAN vehicle path can probe Main Body preferences for comparison with the OEM settings.
