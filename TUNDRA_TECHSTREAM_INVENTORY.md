# 2023 Tundra Techstream signal inventory

## Data List, Active Test, and Customize

Techstream 18.00.008 ships separate paths for live values, temporary service tests, and persistent preferences. MacStream can take a Main Body snapshot over WiCAN Pro v6 with six reads previously checked on the truck. **Probe Openings** and **Customize → Read Current Value** expose raw values for the next round of vehicle validation. In **Try Demo → Tundra**, the lamp test ends after three seconds or on request. **Customize** has simulated preferences with a selection and apply step. Applied Demo values survive a Demo reconnect during the same app run.

| Techstream area | First candidate | Catalog evidence |
| --- | --- | --- |
| Data List | Four door-lock positions, power rear glass, and manual headlight switch | Main Body type 62 records. USB replies have already been decoded on this truck. |
| Data List | Four door-ajar contacts, hood and tailgate contacts, and tailgate lock | Main Body type 62 records. Front right/left and rear right/left are `0x1025`–`0x1028`; hood is `0x102C`; tailgate contact and lock are `0x11E4` and `0x11E9`. App probes use observed Main Body transport. State mapping and ECU support need a live check. |
| Active Test | Illuminated Entry System · Off / On | `JBUnity_P5.ddb` matches `0x2820` across type 67 and 68. Toyota's service procedure calls for the map lamp switch in DOOR mode. |
| Active Test | Front Footwell Lights · Off / On | Main Body `0x2822`, type 67 and 68. Check if equipped. |
| Customize | Interior lights on when a door is unlocked · Disable / Enable | Main Body `0x221B`, type 62 row 412, with a value range of 0–1. |
| Customize | Interior lights timer by driver profile | Main Body `0x2310`, four type 62 records, with a value range of 0–2. Toyota also describes a separate interior light shutoff timer. Keep their choices separate. |
| Customize | Parking lights on unlock and extended headlight lighting | Main Body `0x2275` has a 0–1 catalog range. `0x2276` has a 0–3 range. MacStream displays the raw reading when the ECU replies. |
| Customize | Automatic mirror folding | Main Body `0x22B5` has a 1–3 catalog range. The available operating modes depend on fitted power-folding mirrors. |
| Customize | Lane-change flashes and defrost blower boost | Combination Meter `0x2042` and `0x2045` both use the flash-adjust label with different ranges. A/C `0x2003` is a candidate for automatic defrost fan boost. The matching vehicle routes and value mappings still need confirmation. |
| Active Test | Rear defogger relay, front deicer relay, and seat heaters | A/C type 67 and 68 entries. These describe service operations. Use separate Data List records for Home Assistant feedback. |

Toyota publishes the [2023 Tundra multimedia Vehicle Customize menu](https://assets.sia.toyota.com/publications/en/omnav-s/OM0C054U/pdf/OM0C054U.pdf). Its [Illuminated Entry Active Test procedure](https://lemon-manuals.la/Toyota/2024/Tundra%20Platinum%2C%203.4L%20Eng%20VIN%20A%2C%204WD/Repair%20and%20Diagnosis%20%28Single%20Page%29/Accessories%20%26%20Equipment/Interior%2FIllumination%20Lights/Lighting%20System%20%28Int%29%20-%20Circuit%20Tests%20%282%20Of%202%29/Lighting%20System/Interior%20Light%20Circuit%20%5B05%2F2022%20-%2008%2F2023%20%5D/Procedure/) covers the production interval that includes 2023.

### Reproduce the catalog inspection

Extract the North American diagnostic databases from the supplied Techstream installer. Use the directory containing `m_english.ddb` and the ECU databases. Run the script with Node.js from the MacStream checkout.

```sh
node script/techstream-catalog.cjs "$DDB_DIR" jbunity_p5.ddb 101a 1025 1026 1027 1028 102c 1073 11e4 11e5 11e9 221b 2310 2820 2822
node script/techstream-catalog.cjs "$DDB_DIR" a_c_p5.ddb 2807 2808 2811 2812 2813 2814
node script/techstream-catalog.cjs "$DDB_DIR" --main-body-templates
```

The script joins the type 67 Active Test definitions to type 68 descriptions. It prints raw type 62 metadata for other requested IDs. Type 62 flags vary across ECUs and cannot reliably classify a record. The template mode follows selected logical command records in shared `toyota.ddb` through type 18 to type 17, then resolves the variable-length send and response-check bytes in type 0. It only reads the supplied files. The referenced databases are `jbunity_p5.ddb` (SHA-256 `3abc3b2501e8a256e492f916de8eb2344df61711ccc585a456dc760013c5b90b`) and `a_c_p5.ddb` (SHA-256 `270ae8c7b02348eb6321f9026a27dc8fadb6a3eccd495f04fee10f969960c5e8`).

The [Customize option list](cmd/macstream/tundra_settings.json) combines catalog evidence and publicly listed choices. A choice's Demo index has no established relationship to what the truck stores. The live reader keeps the bytes intact, including values above 1 and short multi-field records. A segmented response stays unavailable for live mapping until the current WiCAN path can establish the full record. [Carista third-generation Tundra options](https://shop.carista.com/apps/supported-cars/toyota/tundra/3rd-gen)

### Native code and remaining verification

- Active Test discovery and initialization live in `getacttstlistp5_dt.dll` and `getacttstinitp5_dt.dll`. The start and stop wrappers both call `DataMonitorRun` in `KgpDataMonitorCtrl.dll`. REA traced the Phase 5 data-ID control path in `DataMonitorPhase5_DT.dll` to template selector `0x9D` at `0x1000D584` and return-control selector `0x64` at `0x1000DDFB`. Both resolve to service `0x2F` in the Main Body catalog. Phase 5 also has a separate routine-control path for other operations.
- Customize uses `getcustomsupportlist.dll` and `getcustomitemlist.dll` for discovery. The latter selects current-value reads by ECU family. `setcustom.dll` calls `GetCurrentDataOnlyP5` to read an existing value. REA traced that helper at `CommandCommon.dll:0x10069000` to frame selector `0xCA` and a two-byte data ID, supporting the service `0x22` probe in MacStream. The two-byte write paths call frame selector `0x74` at `0x1000ADD6` and `0x1000B1B7`. In the Phase 5 Main Body command group 449, that selector resolves to service `0x2E`. Confirming the fitted ECU, constructing the full setting value, and validating the response are needed before a write can be enabled.
- The lamp-test assembly reads a supported-data-ID length cache on one branch at `DataMonitorPhase5_DT.dll:0x1000D3E0`. The catalog's 0–1 selector range describes the control choices. Confirm the fitted ECU's control record length, observe the lamp response, and confirm normal behavior after stopping.
- `setcustom.dll:0x100022C6` calls the Phase 5 current-value helper both before and after its write helper. For the first Customize setting, confirm the original value and the ECU variant, check the value immediately after the change, re-read after reconnecting, and restore the original. Keep vehicle support checks and the app's write path separate from Home Assistant polling.

### ECU evidence before control

`CommandCommon.dll:0x10057B00` selects Phase 5 read template `0xCA`, which resolves to service `0x22`. It checks both type-61 data identifiers and type-67 Active Test identifiers through `CheckDataIdLength` at `0x10058160`. That helper inserts the identifier in the read template and records the successful response length after removing the three-byte service-and-identifier header. Later paths retrieve the cached length. The native code therefore distinguishes the range of a test's selector from the size of the record returned by an actual ECU.

The shared ECU category table links `JBUnity_P5.ddb` to command group 449 through its category key at byte 68. REA confirmed that offset in the `KgpDataCtrl.dll:0x100331D4` category comparator. The previous lookup also included group 418. That key belongs to the lane departure alert category. The extractor now derives the group directly from the Main Body category record.

MacStream's **ECU Evidence** section sends seven fixed reads using the existing Main Body WiCAN transport. Take a reading with the truck awake, change one switch or opening by hand, then choose **Read Again**. MacStream compares the reply status and successful data with the previous capture from that connection. **Copy Evidence** includes the time of the preceding capture and the differences beside the affected records.

| Read | Purpose |
| --- | --- |
| `0x101A` driver lock reference | A previously responsive ID for comparison with the experimental reads. |
| `0xF181` application software identification | Identity candidate from shared command group 449. |
| `0xF186` active diagnostic session | Group 449 defines this read of the current session state. |
| `0x2820` interior lamps | Checks whether the Active Test identifier responds to a read and shows its returned length. |
| `0x221B` interior lights on unlock | Captures the current setting record as raw bytes. |
| `0x11E5` rear sliding glass | Includes the live glass position record in before-and-after comparisons. |
| `0x1073` headlight switch | Includes the live switch record in before-and-after comparisons. |

A complete response shows only its declared data bytes. An ECU negative response displays its numeric code. **SEGMENTED** means the response ended before the declared length, and **NO REPLY** includes the adapter's `NO DATA` outcome. The copied report includes the adapter, capture time, and results. Compare the identity response against the fitted ECU before relying on the catalog's commands. [WiCAN AutoPID test reference](https://docs.meatpi.com/wican-pro/reference/http-api/vehicle/)

The owner supplied this MacStream capture from WiCAN Pro firmware `6.0.0-beta.5` on December 4, 2026 at 4:06:58 p.m. EST.

| Read | Result | Evidence |
| --- | --- | --- |
| `0x101A` driver lock reference | Read OK | One data byte, `01`. |
| `0xF181` application software identification | Segmented | First frame received. The full record and its length are unverified. |
| `0xF186` active diagnostic session | Unavailable | MacStream reported `invalid Main Body reply for 22 F186`. |
| `0x2820` interior lamps | Unavailable | MacStream reported `invalid Main Body reply for 22 2820`. |
| `0x221B` interior lights on unlock | Read OK | One data byte, `01`, from the customization setting. |

The two successful reads establish one-byte records on this truck. The invalid replies leave support for those reads unresolved. The report contains no ignition or sleep state, so parked availability is unverified.

A follow-up USB test on the same firmware completed all five reads using service `0x22`. WiCAN initially returned `NO DATA` with no payload for `0xF186` and `0x2820`. MacStream had attempted to decode that empty payload as a frame. Both reads returned one byte on retry with a longer fixed wait, and both also answered in subsequent tests with normal adaptive timing. The cause of the initial missed replies remains unverified.

| Read | Follow-up result |
| --- | --- |
| `0xF181` | 17 data bytes across four ISO-TP frames after enabling extended-address flow control. The record contains ASCII `8922F0C01100` between an initial `01` and four zero bytes. |
| `0xF186` | One data byte, `01`. |
| `0x2820` | One data byte, `00`. See the controlled lamp check below. |

#### Controlled lamp check

On December 4, 2026, the owner operated the overhead switch and driver's door by hand. MacStream's WiCAN transport sent only `22 28 20` and took three reads in each condition.

| Time (EST) | Physical condition | Data bytes |
| --- | --- | --- |
| 4:23:50 p.m. | Manual OFF, interior lamps off | `00`, `00`, `00` |
| 4:24:11 p.m. | Manual ON, interior lamps lit | `00`, `00`, `00` |
| 4:24:56–57 p.m. | Switch in DOOR mode, driver's door open, interior lamps lit | `00`, `00`, `00` |

The read stayed at `00` across all nine replies. It cannot distinguish lamp output in the tested conditions. The catalog identifies the same ID for the Illuminated Entry Active Test, but this check leaves the meaning of the read byte unresolved.

This inventory starts with the North American Techstream V18.00.008 catalog and the owner's 2023 Tundra Limited CrewMax 4×4. Toyota's catalog covers many vehicles and option packages. A catalog entry establishes that Techstream knows the label. A live read establishes that this truck answers it. A controlled change establishes what the result represents.

The packaged evidence is `Toyota.ddb` category table 16 and the ECU-specific `.ddb` files. For the 64-byte type 62 records below, the primary label key at byte 24 resolves in `M_English.ddb`. The data identifier is at byte 54. The previously verified Main Body left front door-lock record (`JBUnity_P5.ddb` type 62 row 8, `0x101A`) anchors that interpretation. The table also contains Active Test and customization items, so a matching label by itself is insufficient to establish a live status.

## Cameras

The U.S. 2023 Limited includes the rear backup camera. Panoramic View Monitor is package-dependent. Toyota's Techstream guide shows separate **Circumference Monitoring Camera Control Module** and **Front Recognition Camera** entries on a 2023 Tundra HEV. Front Recognition Camera is the driver-assistance camera. [2023 Tundra brochure](https://www.toyota.com/content/dam/toyota/brochures/pdf/2023/tundra_ebrochure.pdf) · [Toyota Techstream guide](https://techinfo.toyota.com/techInfoPortal/staticcontent/en/techinfo/html/prelogin/docs/tslinstalltinfo.pdf)

| Module | Catalog evidence | Verification |
| --- | --- | --- |
| Circumference Monitoring Camera Control Module | `CMCCM_P5.ddb` type 62 lists camera switch and reverse signal terminal voltage (rows 10–11), per-camera blockage and invalid-image flags for front, rear, left and right (rows 15–30 and 40–44), and configuration flags for PVM, MTM, backup guide, bed and auxiliary cameras (rows 64–79). | Catalog only. These include health, inputs and equipment flags. |
| Panoramic View Monitor | `MAV_P4.ddb` type 10 has four camera availability checks (rows 21–24), camera switch (row 59), and reverse position (row 60). | This is a separate catalog family. Live availability on this truck is unverified. |
| Rear Camera and Front Recognition Camera | `RC_P5.ddb` and `Fr_Camera_P5.ddb` have separate Techstream category entries. | The module list for this truck has yet to be checked for these categories. |

The owner confirmed the factory display offers both the 360° and bed views. That matches the supplied panoramic wiring sheet, which shows five shielded camera connections to the parking assist ECU at the left end of the dash. CAN is a separate connection. Toyota documents a single processed GVIF video output from the parking assist ECU to the factory radio/display. Panoramic camera wiring (local PDF, not in this repo) · [Toyota PVM system description](https://lemon.dogeware.me/Toyota/2023/Tundra%20TRD%20Pro/Repair%20and%20Diagnosis%20%28Single%20Page%29/Accessories%20%26%20Equipment/Infotainment/Panoramic%20View%20Monitor%20System%20-%20Diagnostics%20-%20Introduction/Panoramic%20View%20Monitor%20System/System%20Description%20%5B11%2F2021%20-%20%5D/System%20Description%20%5B11%2F2021%20-%20%5D/)

| Video source | Parking assist ECU connector |
| --- | --- |
| Front grille camera | `A84` |
| Left mirror camera | `I111` |
| Right mirror camera | `I112` |
| Tailgate-handle camera | `I114` |
| Roof-mounted bed camera | `O34` |
| Processed factory video | `I109` to radio/display connector `I110`, `GVO+` and `GVO−` |

### Factory video recording

- **Record five independent channels.** Capture upstream of the parking assist ECU. This requires five receiver channels matched to the installed camera serializers, with a way to preserve the original ECU connection and camera operation. A physical teardown of Toyota camera `86790-0C250` identified a Sony GVIF chip. The exact GVIF generation, link mode, camera initialization and connector compatibility on this truck still need confirmation. NetVision's **GVI-4960** is a GVIF2-to-MIPI CSI-2 receiver. Its **SVM-06** converts supported MIPI video to USB UVC and HDMI. They are bench evaluation hardware. Their documentation does not establish in-vehicle pass-through or Tundra compatibility. [Camera teardown](https://www.techinsights.com/ko/node/49799) · [Sony GVIF specifications](https://www.sony-semicon.com/en/products/lsi-ic/gvif.html) · [NetVision receiver](https://www.net-vision.co.jp/product/new/English/GVI-4960_specification_en.pdf) · [NetVision capture board](https://net-vision.co.jp/sv-english/product/svm-06/)
- **Record the selected factory view.** A compatible active GVIF pass-through receiver on `I109`–`I110`, with a secondary HDMI or UVC output, would record the composed image the factory system sends. A single output here cannot provide five independent source channels. The KEIYO AN-S142 converts GVIF to HDMI for specified Toyota systems, but its posted fit list does not include this Tundra. Phoenix lists a Tundra replacement radio with OEM 360 retention and HDMI out. Its documentation does not establish that factory parking video reaches that HDMI output. [KEIYO fit list](https://shop.keiyoeng.co.jp/items/112728874) · [Phoenix Tundra radio](https://phoenixautomotiveco.com/products/13-3-android-13-fast-boot-navigation-radio-for-2022-2023-toyota-tundra)
- **Verify availability before designing continuous recording.** Toyota's recall filing for an earlier Tundra PVM variant describes camera signals being activated as needed by the ECU. The first hardware test should be one spare camera matching the installed part number on a bench, with a vendor-confirmed receiver, followed by testing whether all five sources remain active in the intended vehicle state. Keep the original parking camera circuit intact during the bench work. The windshield driver-assistance camera and any optional digital-mirror camera are outside this five-channel parking system. [Toyota PVM filing](https://static.nhtsa.gov/odi/rcl/2022/RMISC-22V285-4571.pdf) · [Toyota 2023 equipment brochure](https://www.toyota.com/content/dam/toyota/brochures/pdf/2023/tundra_ebrochure.pdf)

For a first recording of the **factory-selected view**, check aftermarket 360° camera-retention decoders before buying bench hardware. The owner found a Land Cruiser/Prado/Lexus **LVDS-to-CVBS** box. Its listing does not establish Tundra fitment. The SKYFAME CAN7818 listing is a closer lead because its documentation names a **2024 Tundra with 360° view**. It leaves 2023 compatibility and standalone RCA output unresolved. Ask the seller to identify the exact box and harness, confirm the input is the 2023 Tundra parking ECU's `I109`–`I110` GVIF link, and demonstrate that bed and 360° selections appear on its composite output with the factory display still working, without the Android radio. Verified CVBS could go straight to an **Elgato Video Capture** USB device on the Mac. This path uses the existing cameras and parking assist ECU. [Owner's decoder listing](https://www.ebay.com/itm/267200505381) · [SKYFAME decoder documentation](https://manuals.plus/ae/1005010332085440) · [Elgato composite capture](https://help.elgato.com/hc/en-us/articles/360028241831-Elgato-Video-Capture-Manual)

The follow-up search found no documented adapter that meets all three requirements on a 2023 Tundra. G.U. Electronics lists CVBS outputs for its older 8-inch Tundra interface. Beat-Sonic's CS15A lists CVBS camera inputs. SKYFAME describes Android head-unit setup and does not show simultaneous output to the factory screen and a recorder. Toyota's video shows the original views, and a Toyota Century owner's build log demonstrates the GVIF-to-composite conversion concept on different hardware. [G.U. Electronics application list](https://guelec.co.kr/gu-pages/download/GU_Product%20support_List.pdf) · [Beat-Sonic CS15A](https://www.beatsonicusa.com/products/toyota-front-camera-interface-cs15a) · [Toyota PVM walkthrough](https://www.youtube.com/watch?v=eHESr6Jogvg) · [Toyota Century build log](https://toyota100.com/viewtopic.php?p=2420#p2420)

A December 7, 2026 follow-up search found no product documented to output the 2022–2023 Tundra's PVM video as HDMI or CVBS while keeping the factory screen. The KEIYO AN-S142 converts a JDM head unit's GVIF output, not the parking ECU's. Dasaita sells a 2022+ Toyota backup-camera converter ($98) for the single non-PVM camera; it is a cheap bench gamble for `86790-0C250` only if the seller confirms PVM cameras. Toyota's 2025 recall filing describes the display receiving the rear image as "four lanes of camera serial data," which may not match a single GVIF pair. The camera switch shows the moving and see-through views in P (owner's manual OM0C051U, pp. 327–329), so the cameras run parked on demand. Techstream 18.00.008 lists no Active Tests for `CMCCM_P5`, `MAV_P4` or `RC_P5`, so there is no catalog command to force a view. A tundras.com thread asking the same question ended without a working tap. [Dasaita converter](https://www.dasaita.com/products/toyota-oem-backup-camera-converter-for-2022-rav4-tundra-tacoma-corolla-plug-play-factory-camera-retention-adapter) · [Toyota 25V657](https://static.nhtsa.gov/odi/rcl/2025/RCLRPT-25V657-9208.pdf) · [Quick Reference Guide p. 52](https://assets.sia.toyota.com/publications/en/om-s/OM2312QRG/pdf/OM2312QRG.pdf) · [tundras.com thread](https://www.tundras.com/threads/recording-oem-cameras.149037/) · [ZORG 360 camera cable](https://www.zorg-na.com/product/toyota-digital-rear-view-mirror-camera-cable-4206/)

### Bench test the roof bed camera on a Mac

The 2023 Limited high-mount lamp parts diagram lists the roof-mounted bed camera as Toyota **`86790-0C250`**, the rear No. 2 television camera assembly. It lists **`86797-0C360`** as the associated roof camera harness. A used camera with its matching five-position `O36` pigtail would also work for the harness side of the bench setup. The installed camera label and VIN were not inspected. [2023 Limited parts diagram](https://parts.elmhursttoyota.com/v-2023-toyota-tundra--limited--3-4l-v6-gas/electrical--lighting-exterior?assembly=3) · [Camera listing](https://parts.toyotaofnashua.com/oem-parts/toyota-2022-2024-toyota-tundra-camera-867900c250) · [Harness listing](https://parts.kendalltoyota.com/oem-parts/toyota-camera-harness-867970c360)

Toyota's C16A1-87 procedure gives the following camera-side pinout. The 7–8 V value is the voltage Toyota specifies at the disconnected harness with ignition on. Check connector orientation and continuity before bench power, and use a current-limited supply set within the documented range. Use the receiver vendor's wiring instructions for the video pair and `DCSD`. [Toyota bed-camera diagnostic procedure](https://lemon.dogeware.me/Toyota/2023/Tundra%20TRD%20Pro/Repair%20and%20Diagnosis%20%28Single%20Page%29/Accessories%20%26%20Equipment/Collision%2FAvoidance/Panoramic%20View%20Monitor%20System%20-%20Diagnostic%20Codes%20%26%20Symptom%20Tests/Panoramic%20View%20Monitor%20System/DTC%20C16A1-87%3A%20Bed%20Camera%20Image%20Signal%20Missing%20Message%20%5B11%2F2021%20-%20%5D/Procedure/)

| Camera connector | Toyota label | Function |
| --- | --- | --- |
| `O36-1` | `DCV−` | Differential video negative |
| `O36-2` | `DGND` | Camera ground |
| `O36-3` | `DCV+` | Differential video positive |
| `O36-4` | `DCB+` | Camera supply, 7–8 V |
| `O36-5` | `DCSD` | Shield connection as drawn in the panoramic wiring sheet |

The specific camera teardown identifies a Sony GVIF serializer and onsemi AS0149AT imager. The public teardown summary does not name the Sony chip or its GVIF generation. The differential **NetVision GVI-4960-M (MX connector) plus SVM-06** is the receiver and monitor combination to verify for this camera. Ask for a single programmed evaluation setup with a cable for the shielded differential pair, its board power supplies and any startup configuration. NetVision lists the deserializer as made to order with a ten-unit minimum in its brochure. The listed SVM-06 price is ¥198,000 and SerDes boards start at ¥69,000 each. [Camera teardown](https://www.techinsights.com/ko/node/49799) · [NetVision catalog](https://www.net-vision.co.jp/wp-content/uploads/2025/11/SV-ProductInfo_eng.pdf) · [NetVision and distributors](https://net-vision.co.jp/sv-english/company/)

For Mac capture, use the SVM-06's HDMI output and a **Cam Link 4K** if direct USB UVC capture is unavailable. The vendor lists Windows and Linux for the SVM-06's USB path. Elgato documents QuickTime capture on macOS via Cam Link 4K. On a USB-C-only Mac, use a USB 3 data adapter for the Cam Link's USB-A plug. Test the SVM-06's built-in pattern first, then check for receiver link lock and record a short clip from the bed camera in QuickTime Player. The HDMI path addresses Mac capture after the camera link is working. [SVM-06 hardware manual](https://www.net-vision.co.jp/sv-english/dl/SVM-06_Hardware_Specification_1.1.pdf) · [Elgato QuickTime instructions](https://help.elgato.com/hc/en-us/articles/28052718963469-Using-QuickTime-to-record-with-Elgato-Devices-on-macOS)

**Questions for NetVision or Denkei.** Can you bench-decode a Toyota `86790-0C250` camera with an AS0149AT and Sony GVIF, using the `O36` shielded differential pair and separate 7–8 V camera supply? Which receiver and cable does it require? Does it stream without the parking assist ECU, and can you supply a single preconfigured capture setup that produces HDMI without Windows configuration on the owner's side?

### Module scan, December 4, 2026

With WiCAN Pro firmware `6.0.0-beta.5` over USB, the engine running and then the ignition on, MacStream's scripts sent only tester present (`3E 00`) and service `0x22` reads. Thirty-eight addresses answered. Toyota part-number prefixes in `0xF18C` and `0xF181` identify most of them.

| Address | Part prefix | Module |
| --- | --- | --- |
| `0x700` | 89661 | Engine ECU. It answers enhanced `0x22` reads here. `0x7E0` and `0x7E1` returned nothing to 249 sample reads. |
| `0x701`, `0x741` | 8953x | 4WD and transfer candidates |
| `0x7A1` | 8965x | Electric power steering |
| `0x7B0` | 89541 | ABS and VSC |
| `0x7C0` | 83800 | Combination meter. 67 of 103 catalog reads timed out; retry with a longer wait. |
| `0x7C4` | 8865x | A/C |
| `0x780`, `0x7F1` | 89170 | Airbag. Both addresses return the same identification. |
| `0x750` / `40` | 89221 | Main Body |
| `0x750` / `41`, `42` | 88162 | Blind spot monitor sensors |
| `0x750` / `4A`, `4D` | 8264x, 8273x | Power distribution candidates |
| `0x750` / `5F` | 89111 | Central gateway |
| `0x750` / `67` | 8934x | Clearance sonar candidate |
| `0x750` / `6D` | 8646x | Forward camera candidate |
| `0x750` / `7B` | 8679x | Panoramic view monitor candidate |
| `0x750` / `0F` | 8821x | Forward radar candidate |
| `0x750` / `B5` | 89990 | Smart key |
| `0x750` / `C7` | 8674x | Telematics. It returns the VIN at `0xF190`. |

Unconfirmed: `0x726`, `0x790`, `0x791`, `0x7B3`, `0x7D0` and gateway targets `1E`, `2A`, `2B`, `6B`, `6C`, `70`, `79`, `7A`, `7C`, `AE` and `E9`. Gateway targets `90`–`93`, `A5`, `A6`, `AB`–`AD` and `EC` answered every request with `0x7F 0x12` or `0x11`.

Replaying the stored dumps with `--compare-captures` counted 3 of 103 Combination Meter IDs with data. A full catalog pass returned data for 142 of 590 Main Body IDs and 200 of 722 Engine IDs. [MacStream's signal list](cmd/macstream/tundra_signals.json) keeps the 239 that describe current state, with the captured bytes as samples. Each entry records its evidence status. State labels appear only where a controlled change on this truck confirmed them: the driver lock, rear glass and manual headlight switch. The other three locks share the driver lock's labels and stay USB RESPONSE until each is seen in both states. It leaves out Customize records `0x2200`–`0x23FF`, Active Test IDs and the clock records `0x0102` and `0x0109`. A reply establishes that the ID answers. Its meaning still needs one controlled physical change. The raw captures are in the tundra repository under `captures/2026-12-04-module-scan`.

## Glass and roof

An 83-second USB CAN monitor capture covered an ignition-off fob Lock tap, a 10-second pause, and a roughly three-second Lock hold. The owner confirmed the tap locked the truck. WiCAN received 83 frames on `0x45A` and 36 on `0x4E0`, with one unchanged payload per ID and no additional IDs. The capture did not provide a hold-specific event at the OBD port.

Toyota's door-lock Data List describes the mechanical cylinder as a dedicated switch input. The window motor's UP Active Test is a separate service operation. Toyota warns that it disables jam protection, so it does not provide the protected close operation needed for a fob-triggered automation. [Toyota door-lock Data List](https://lemon.dogeware.me/Toyota/2023/Tundra%20TRD%20Pro/Repair%20and%20Diagnosis%20%28Single%20Page%29/Body%20%26%20Frame/Door%20Locks/Power%20Door%20Lock%20Control%20System%20-%20Diagnostics%20-%20Introduction/Power%20Door%20Lock%20Control%20System/Data%20List%20%2F%20Active%20Test%20%5B11%2F2021%20-%2008%2F2024%5D/Data%20List%20%2F%20Active%20Test%20%5B11%2F2021%20-%2008%2F2024%5D/) · [Toyota window motor diagnostic procedure](https://lemon.dogeware.me/Toyota/2023/Tundra%20TRD%20Pro/Repair%20and%20Diagnosis%20%28Single%20Page%29/Body%20%26%20Frame/Windows/Power%20Window%20Control%20System%20-%20Diagnostic%20Codes%20%26%20Symptom%20Tests/Power%20Window%20Control%20System/DTC%20B2311%3A%20Power%20Window%20Motor%20Malfunction%20%5B05%2F2022%20-%20%5D/Procedure/)

USB retest with the truck parked and the ignition on showed that fob closing (`0x224C`) returned `0x31` in both the default and extended diagnostic sessions. The ECU confirmed entry into the extended session, where fob opening (`0x224D`) still returned `01`. After MacStream restored the default session, metal-key closing (`0x224A`) still returned `01`. This retest did not write either setting.

The metal-key close preference was enabled over USB with the truck parked, engine off and ignition on. The Main Body ECU rejected the write in the default diagnostic session with `0x7F`. MacStream now uses the standard extended diagnostic session for this one setting, returns to the default session, and reads the stored value before reporting success. A fresh WiCAN connection returned `01` after the change. With the ignition off, the owner confirmed that turning and holding the metal key toward Lock closed a partially open side window.

A read-only USB comparison on the owner's parked 2023 Tundra Limited returned `01` for fob opening (`0x224D`), `00` for metal-key closing (`0x224A`), and `0x31` (Request Out Of Range) for fob closing (`0x224C`). The same Main Body ECU answered the two neighboring reads. The metal-key record is available in MacStream Customize. Its value is consistent with Toyota's default-off setting, and the physical behavior still needs verification. Toyota documents the metal-key close operation in the [2023 Tundra owner's manual, pp. 162 and 535](https://cdn.dealereprocess.org/cdn/servicemanuals/toyota/2023-tundra.pdf#page=162).

The Main Body catalog distinguishes mechanical-key window closing (`0x224A`), wireless window closing (`0x224C`), and wireless window opening (`0x224D`). Toyota's 2023 U.S. owner’s manual documents fob opening and mechanical-key closing. The Tundra service manual's Customize table lists wireless closing for configurations equipped to support it. Carista's third-generation Tundra list also describes mechanical-key closing. [2023 Tundra owner’s manual](https://cdn.dealereprocess.org/cdn/servicemanuals/toyota/2023-tundra.pdf) · [Toyota power-window Customize procedure](https://lemon-manuals.la/Toyota/2024/Tundra%20Platinum%2C%203.4L%20Eng%20VIN%20A%2C%204WD/Repair%20and%20Diagnosis%20%28Single%20Page%29/Body%20%26%20Frame/Windows/Power%20Window%20Control%20System%20-%20Diagnostics%20-%20Introduction/Power%20Window%20Control%20System/Customize%20Parameters%20%5B11%2F2021%20-%20%5D/Customize%20Parameters%20%5B11%2F2021%20-%20%5D/) · [Carista Tundra coverage](https://shop.carista.com/apps/supported-cars/toyota/tundra/3rd-gen)

| Opening | Catalog evidence | Verification |
| --- | --- | --- |
| Rear sliding glass | `JBUnity_P5.ddb` type 62 row 263, **Back Glass Courtesy Switch Status**, `0x11E5`. | USB read returned data byte `00` fully closed, `01` partly open, and `00` after closing again, with the switch released each time. WiCAN's `TundraRearGlassClosed` uses `1-B5`, so 1 means fully closed. |
| Left front, right front, left rear and right rear | Main Body rows 213–224 list each door's AUTO/UP/DOWN switch. Rows 197–212 describe jam-protection margins. Four separate door motor files (`D_Motor_P4.ddb`, `P_Motor_P4.ddb`, `RL_Motor_P4.ddb`, `RR_Motor_P4.ddb`) each contain **Glass Position Information** at type 10 row 3. | The switch rows represent commands at the switches and the margins describe anti-pinch regions. The glass-position records are freeze-frame leads. A current open/closed state or travel percentage is still unverified for all four doors. |
| Panoramic moonroof | `JBUnity_P5.ddb` rows 268–272 list open, close, up, down and vent switch inputs. Row 278 lists initialization. | These are input and initialization leads. No confirmed live glass position or sunshade position. |

The wiring set shows a physical **Back Window Courtesy Switch**. Toyota's service information identifies the panoramic roof open/close entries as console switch inputs. Power windows wiring (local PDF, not in this repo) · [Toyota panoramic roof service procedure](https://lemon.dogeware.me/Toyota/2023/Tundra%20TRD%20Pro/Repair%20and%20Diagnosis%20%28Single%20Page%29/Body%20%26%20Frame/Sun%20Roof%2FT-Top%2FConvertible%20Top/Panoramic%20Moon%20Roof%20System%20-%20Diagnostic%20Codes%20%26%20Symptom%20Tests/Panoramic%20Moon%20Roof%20System/DTC%20B2343%3A%20Position%20Initialization%20Incomplete%20%5B11%2F2021%20-%20%5D/Procedure/)

## Belts, climate and lights

| System | Catalog evidence | Interpretation and remaining check |
| --- | --- | --- |
| Seat belts | `JBUnity_P5.ddb` rows 382–383, driver buckle and passenger buckle/occupancy warning switch. `Meter_P5.ddb` rows 25–31 list front buckles and rear right, left and center buckle/occupancy fields. `A_B_CAN_P5.ddb` rows 5–8 list driver, passenger and second-row outboard buckle status. | Main Body rejected the driver-buckle read (`0x1F04`) with UDS response `0x31`. The Combination Meter and SRS Data List entries are separate leads. Passenger and rear warning fields may combine buckle and occupancy. |
| Seat-belt reminders | `Meter_P5.ddb` rows 68–74 list buzzer configuration. Rows 123–125 refer to warning-lamp Active Tests. | The configuration describes whether a reminder is enabled. A live audible-chime state has yet to be found. |
| A/C and heater | `A_C_P5.ddb` room and ambient temperature (`0x1001`, `0x1002`), right and left front outlet temperature (`0x1031`, `0x1032`) and setpoints (`0x1036`, `0x1037`). | Validate temperature units, ECU route and response. The catalog blower-level and A/C driving-demand Active Tests are separate. |
| Rear defogger | `PowIntegr_4_P5.ddb` rows 38–40 list input signal, output signal and output current under `0x1410`. | Match the fitted Power Distribution Box and check the fields against the dashboard button. Front air defrost and electrical windshield deicer remain separate open items. |
| Heated seats | `A_C_P5.ddb` rows 20–23 list left and right front/rear heater thermistors (`0x1012`–`0x1015`). | Resistance in kΩ is a sensor reading. Heater level and rear equipment are unverified. |
| Lights | `JBUnity_P5.ddb` has cargo and dome inputs (`0x105B`–`0x105D`), automatic high-beam and headlight switches (`0x1072`, `0x1073`), and ambient light (`0x1078`). `PowIntegr_1_P5.ddb` includes low/high/fog/brake lamp output fields. `PowIntegr_4_P5.ddb` includes tail and reverse lamp output fields. | `0x1073` returned `00` in OFF and `01` in manual HEAD over USB. WiCAN's `TundraHeadlightSwitchOn` uses `B5`. This test covers manual switch position. Lamp output and automatic-mode behavior remain unverified. |

Toyota's quick reference guide documents reminder indicators and the buzzer. Toyota service information confirms separate readout and Active Test entries for climate, seat heating and the rear defogger. [2023 Tundra quick reference guide](https://assets.sia.toyota.com/publications/en/om-s/OM2312QRG/pdf/OM2312QRG.pdf) · [Toyota rear defogger Data List](https://lemon.dogeware.me/Toyota/2023/Tundra%20TRD%20Pro/Repair%20and%20Diagnosis%20%28Single%20Page%29/Accessories%20%26%20Equipment/Heated%20Glass%2FDefoggers/Window%20Defogger%20System%20-%20Diagnostics%20-%20Introduction/Window%20Defogger%20System/Data%20List%20%2F%20Active%20Test%20%5B11%2F2021%20-%20%5D/Data%20List%20%2F%20Active%20Test%20%5B11%2F2021%20-%20%5D/)
