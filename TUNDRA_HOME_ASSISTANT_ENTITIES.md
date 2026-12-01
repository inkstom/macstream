# Tundra entities for Home Assistant

This inventory applies to the 2023 Tundra Limited CrewMax 4×4. The 31 entities below have live USB reads on this truck. All 31 advanced on the WiCAN AutoPID poller over USB. Home Assistant received values for all 31 while the truck was awake. The shutdown test showed that this Home Assistant installation retains cached values while WiCAN sleeps. The remaining rows are candidates pending live validation. [WiCAN profile](vehicle_profiles/toyota/tundra_2023_limited.json) · [Techstream evidence](TUNDRA_TECHSTREAM_INVENTORY.md) · [Integration setup](TUNDRA_HOME_ASSISTANT.md)

## Verified over USB

| Entity | Home Assistant representation | Source and meaning |
| --- | --- | --- |
| Engine RPM | Sensor, rpm | Standard OBD-II engine speed. |
| Vehicle speed | Sensor, km/h | Standard OBD-II vehicle speed. |
| Coolant temperature | Temperature sensor, °C | Standard OBD-II engine coolant temperature. |
| Calculated engine load | Sensor, % | Standard OBD-II calculated load. |
| Throttle position | Sensor, % | Standard OBD-II throttle position. |
| Driver door locked | Binary sensor | Main Body lock position, checked in both positions. |
| Front passenger door locked | Binary sensor | Main Body lock position, observed locked on this truck. |
| Rear left door locked | Binary sensor | Main Body lock position, observed locked on this truck. |
| Rear right door locked | Binary sensor | Main Body lock position, observed locked on this truck. |
| Rear sliding glass | Window binary sensor | Main Body contact, verified closed → partly open → closed. The source reports `1` for closed. Invert it for a window entity whose `on` means open. |
| Manual headlight switch | Binary sensor | Main Body switch, verified in OFF and manual HEAD. Lamp output and AUTO behavior need a separate read. |
| Fuel level | Sensor, % | `012F`, approximately 98% during the idle test. |
| Engine module voltage | Voltage sensor, V | `0142`, approximately 14.0 V from the engine ECU (`0x7E8`). |
| Barometric pressure | Pressure sensor, kPa | `0133`, 98 kPa absolute. |
| EVAP absolute pressure | Pressure sensor, kPa | `0153`, approximately 98 kPa absolute. |
| Fuel rail pressure A and B | Two pressure sensors, kPa | `016D`, measured gauge pressure for the two supported rails. Approximately 21,800 and 380 kPa during the idle test. |
| Boost sensor A | Pressure sensor, kPa | `0170`, approximately 98.5 kPa absolute at idle. |
| Engine oil temperature | Temperature sensor, °C | `015C`, 71 °C at the end of the test. |
| Outside air temperature | Temperature sensor, °C | `0146`, 24 °C at the end of the test. |
| Intake air temperature, banks 1 and 2 | Two temperature sensors, °C | `0168`, 24 °C for both bank sensor 1 fields. |
| Charge air cooler temperature | Temperature sensor, °C | `0177`, 35 °C for bank 1 sensor 1. |
| Odometer | Distance sensor, km | `01A6`, 48,965.2 km during the idle check. |
| Engine runtime | Duration sensor, s | `011F`, increased between samples with the engine idling. |
| Short- and long-term fuel trims | Four sensors, % | `0106`–`0109`, short- and long-term correction per bank. |
| Mass airflow sensors A and B | Two sensors, g/s | `0166`, around 1.3–1.4 g/s per sensor at idle. |

### Live standard PID discovery

The USB scan followed the support bitmaps through `01A0`. It found 61 advertised data PIDs and five continuation entries (`20`, `40`, `60`, `80`, `A0`). The data PIDs below use Mode `01`. Advertising a PID does not guarantee that each field in its record is populated.

- `01 03 04 05 06 07 08 09 0C 0D 0E 11 13 1C 1F 21 2E 2F 30 31 33 34 35 38 39 3C 3D 3E 3F 41 42 43 44 45 46 47 49 4A 4C 4D 4E 51 53 55 56 57 58 5C 62 63 65 66 68 6D 70 77 87 8E 9D 9E A6`

The engine did not advertise the older single-value fuel-pressure requests (`010A`, `0122`, `0123`, `0159`), intake manifold pressure (`010B`), or single-value intake temperature (`010F`). Use the supported multi-field `016D`, `0170`, and `0168` records for the corresponding measurements. The three replies span two CAN frames. WiCAN beta.5's profile test payload includes the ISO-TP continuation byte, which the verified expressions skip. Each of the 12 new expressions was evaluated on WiCAN over USB with a Main Body door-lock read before it. The updated profile was loaded over USB. All 31 parameter timestamps advanced on the device over successive poll cycles. Reloading the existing WiCAN integration registered its local webhook. Home Assistant received numeric values for all 31 profile entities. In the 15-second changed-only push mode, 12 entity report timestamps advanced between the two Home Assistant samples, including engine runtime from 832 to 847 seconds. All 31 AutoPID timestamps advanced on WiCAN.

## Next entities to validate

| Area | Suggested entities | Source and validation |
| --- | --- | --- |
| Availability and battery | WiCAN online, vehicle data stale, age of the last vehicle update, adapter supply voltage in V | WiCAN diagnostics. Test fresh readings, parked sleep, loss of Wi-Fi, and wake-up separately. Treat adapter voltage as supply voltage, with battery state of charge as a separate unknown. |
| Doors and tailgate | Four door-ajar binary sensors, hood open, tailgate open, tailgate lock, all doors locked, any opening ajar | Main Body and applicable door/tailgate ECUs. Derive all-closed and all-locked only from fresh readings from every component used in the calculation. |
| Glass and roof | Four door windows closed/open, position in % if available, moonroof open/tilted, sunshade open or position | Verify whether the Techstream leads report physical position. Window and roof switch inputs represent button activity and cannot establish settled position. |
| Ignition, engine and remote start | Ignition mode, engine running, hybrid READY if applicable, remote-start active and remaining runtime if reported, gear position, parking brake | Standard OBD-II can support engine-running inference while awake. Use a verified vehicle mode or remote-start status source for READY and remote-start confirmation. Verify the truck powertrain before planning hybrid entities. |
| Fuel and trip | Fuel level in %, odometer and trip in km, remaining range in km, fuel rate in L/h or consumption in L/100 km | Start with supported standard OBD-II fuel PIDs. Validate meter or powertrain values for odometer, range and trip against the cluster. |
| Temperatures and electrical | Ambient and cabin temperature, oil and transmission temperature in °C, charging or DC/DC state if reported | Look in standard OBD-II, A/C, powertrain and charging systems. Cross-check temperatures with known cold and warm conditions. |
| HVAC | Cabin temperature, driver and passenger targets in °C, fan level or %, HVAC mode, A/C request and actual operation, recirculation, front defrost and wiper deicer | A/C ECU has temperature and setpoint leads. Verify button requests and actual operation independently. Expose the values as sensors until a control path is verified. |
| Heated glass and seats | Rear defogger input and output, output current in A, front/rear seat heat levels, seat ventilation levels, heated steering wheel state | Power Distribution Box has rear defogger leads. Seat-heater resistance may provide a diagnostic reading in kΩ. It cannot substitute for a verified seat heat level or switch state. Check fitted equipment. |
| Exterior and interior lights | Low and high beams, tail, brake, reverse, fog, DRL, cargo and dome lamp outputs, automatic high beam, ambient light if units are confirmed | Main Body and power distribution catalogs. Keep switch positions, requests, and actual lamps distinct. Add transient signals only if they serve a dashboard or alert. |
| Tires | Pressure per road wheel in kPa or psi, tire temperature in °C if reported, low-pressure warning, optional spare pressure | TPMS ECU or Combination Meter. Validate the physical wheel-to-sensor mapping and check when pressures refresh after parking. |
| Belts and occupants | Driver and passenger buckle, reported rear buckle and occupancy states, seat belt warning indicators | Combination Meter/SRS leads. Main Body rejected the driver-buckle read. A buzzer-enable setting is separate from a live audible alarm. |
| Drive and chassis | 4WD range, axle lock state if fitted, brake warning and selected relevant assistance faults | Confirm the fitted trim modules and status definitions. Prefer fault summaries for normal monitoring. |
| Camera and parking | Per-camera blocked or invalid flags, parking assist fault state, selected PVM view if reported, optional local `camera` entity | Camera health has Techstream leads. Factory video requires a separate capture source and can follow the active factory view if the interface supports it. A WiCAN reading alone supplies no video. |
| Diagnostic and maintenance | Check engine light, current/pending DTC counts and latest scan time, service reminder, oil life if reported, adapter firmware and last successful poll | Use supported OBD-II, meter or adapter diagnostics. Run module health scans on demand and expose a compact summary. A code count of zero requires a completed scan. |
| Optional location | Position, GPS fix, last fix time | A compatible WiCAN GPS accessory or another local source. A retained fix can show where the truck was last seen. |

Keep diagnostic controls in MacStream. Represent truck state with sensors or binary sensors and introduce Home Assistant controls only after the matching command path and independent feedback have been verified. WiCAN can retain the last values while asleep or away. MeatPi documents `wican_data_stale` and `last_successful_update`. Neither attribute appeared on the monitored readings in this Home Assistant installation during shutdown or sleep. [MeatPi integration and freshness attributes](https://docs.meatpi.com/wican-pro/send-data/home-assistant/)

### Sleep and wake timing

With WiCAN powered by the OBD port and USB disconnected, the first low-voltage observation was 12:36:00 EST. WiCAN paused AutoPID by 12:36:06. Home Assistant showed 0 RPM and `ecu_status` off at 12:36:11. WiCAN stopped responding on Wi-Fi at 12:41:01, consistent with its configured 5-minute delay at 13.3 V.

At the 12:54:00 check, Home Assistant still held numeric values for all 31 and showed `ecu_status` off. None was unavailable or labeled with `wican_data_stale`. Home Assistant had re-reported retained values at 12:45:56 while WiCAN was offline, so a Home Assistant report timestamp can move without a fresh vehicle sample on this setup. No restart was observed in this measurement window, so wake and refresh timing remain open.

### PID and Data List queue

Standard requests below include the `01` service byte. See the live discovery results above for the verified variants. Toyota's two-byte Data IDs are specific to the named ECU and need their own response and scaling checks. [SAE Diagnostic Digital Annex](https://saemobilus.sae.org/standards/j1979da_202305-j1979-da-digital-annex-e-e-diagnostic-test-modes) · [python-OBD command definitions](https://github.com/brendan-w/python-OBD/blob/master/obd/commands.py)

| Order | System | Read candidates and verification |
| --- | --- | --- |
| 1 | Engine baseline, fuel and electrical | Compare `012F` fuel level against the cluster and `0142` engine module voltage against the adapter voltage. `0106`–`0109` are short- and long-term fuel trims by bank. The ECU also returned a two-sensor `0166` mass-airflow record. The airflow, four fuel trims, engine runtime, and odometer were verified and added. |
| 2 | Powertrain pressures and temperatures | The live discovery table covers fuel rail, barometric, EVAP, boost, oil temperature, and air temperature. Look in Toyota's ECM/ECT Data List for oil pressure and transmission-fluid temperature. |
| 3 | Tires | Toyota's Tire Pressure Monitor Data List has inflation pressure by transmitter ID on this generation. Find the exact ECU route and record layout, then map the reported IDs to physical corners and verify when they update. [Toyota TPMS service procedure](https://lemon-manuals.la/Toyota/2024/Tundra%20Limited%2C%204D%20Pickup%20Extra%20Cab%2C%20RWD/Repair%20and%20Diagnosis/Suspension/Wheels%20%26%20Tire%20System/Tire%20Pressure%20Warning%20System%20-%20Service%20Information/Tire%20Pressure%20Warning%20Receiver/Registration%20%5B11%2F2021%20-%20%5D/Procedure/) |
| 4 | Climate | Toyota A/C ECU candidates `0x1001` cabin, `0x1002` outside, `0x1031`/`0x1032` front outlets, and `0x1037`/`0x1036` driver/passenger targets. Power Distribution Box `0x1410` is a rear-defogger record with input, output and current leads. Verify both ECU routes and test heat, A/C and defogger one control at a time. |
| 5 | Wipers and belts | Toyota documents Main Body wiper-module communication as `STOP`/`OK`. Look for separate switch position and actual movement. For belts, start with the Combination Meter's buckle and occupancy entries. The Main Body driver-buckle `0x1F04` probe was rejected. Verify the front and rear states seat by seat. [Toyota wiper Data List](https://lemon.dogeware.me/Toyota/2023/Tundra%20TRD%20Pro/Repair%20and%20Diagnosis%20%28Single%20Page%29/Accessories%20%26%20Equipment/Wiper%2FWasher%20Systems/Wiper%20System%20%2F%20Washer%20System%20-%20Diagnostics%20-%20Introduction/Wiper%20And%20Washer%20System/Data%20List%20%2F%20Active%20Test%20%5B11%2F2021%20-%20%5D/Data%20List%20%2F%20Active%20Test%20%5B11%2F2021%20-%20%5D/) |
| 6 | Location | Use a supported local GPS source for latitude, longitude and fix age. WiCAN Pro can publish a USB GPS receiver's fix to Home Assistant in USB accessory mode. The same connector is used in device mode for MacStream USB Ethernet. For physical sensor locations, use Toyota's wiring and component-location diagrams. [WiCAN USB accessories](https://docs.meatpi.com/wican-pro/connectivity/usb-accessories/) |

Start with the engine ECU's `0100`, `0120` and `0140` support bitmaps and follow the continuation indicator when it advertises another range. MacStream currently filters responses to its built-in signal list. Before publishing a new entity, record the request, responding ECU, byte layout, units and a repeatable comparison with the truck. Recheck update freshness after mixing requests to different ECUs in one WiCAN profile.

### First validation pass

- [x] Verify that all 31 entities receive values in Home Assistant while awake and that changed readings are reported live.
- [ ] Confirm displayed units and state polarity for the Home Assistant entities.
- [ ] Verify adapter voltage, availability, sleep and wake across an ignition cycle.
- [ ] Use **Tundra → Probe Openings** for the four door contacts, hood contact, tailgate contact, and tailgate lock. Change one state at a time, read with the switch released, and repeat after restoring the original state. Add each sensor to the WiCAN profile once its response and polarity are confirmed.
- [ ] Validate fuel level and ignition/engine state. Add the readings that have stable signals on this truck.
- [ ] Validate tire pressures, climate/defogger, then any useful lamp, seatbelt and camera health states against the truck.
