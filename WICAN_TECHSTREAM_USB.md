# WiCAN Pro v6 USB diagnostic session on the 2023 Tundra

For native macOS diagnostics, use [MacStream's direct WiCAN connection](README.md#wican-pro-v6). This page describes the separate workflow for Toyota's original Windows software.

This walkthrough checks the owner's 2023 Tundra Limited CrewMax 4×4 using a Windows 11 computer, WiCAN Pro v6, and a licensed Techstream or GTS+ installation. USB network mode gives Windows a direct network link to WiCAN over the cable. Record the truck's powertrain and available Data List items during the session.

## 1. Verify the USB link

1. Park outdoors, select Park, set the parking brake, and leave a window down for the lock test. Start with ignition ON and the engine off. Use the vehicle's normal controls for any checks that require the vehicle to be running. [CDC carbon monoxide guidance](https://www.cdc.gov/carbon-monoxide/about/index.html)
2. Plug WiCAN into the truck's OBD-II port. Open the WiCAN web interface using its existing Wi-Fi connection. Record the full firmware build string. Under **USB → Settings**, set **Connector role → Device** and **Show advanced → USB device class → CDC-NCM**. Click **Submit**. [MeatPi USB setup](https://docs.meatpi.com/wican-pro/connectivity/usb-accessories/)
3. In **J2534 → J2534 settings**, enable **J2534**, leave **Expose on LAN** off and **Exclusive bus** on, and click **Submit**. WiCAN may restart. [MeatPi J2534 setup](https://docs.meatpi.com/wican-pro/send-data/j2534/)
4. Connect a data-capable USB cable from WiCAN directly to Windows. In the **Windows** browser, open `http://192.168.82.1`. The WiCAN page must open from Windows before moving on. If it does not, check that WiCAN is awake, the cable carries data, and Windows sees the new network adapter. If Windows is a VM on a Mac, attach the USB device to the Windows guest and check the same URL from inside the guest. Use of this exact combination in a VM is unverified. [MeatPi USB and J2534 setup](https://docs.meatpi.com/wican-pro/send-data/j2534/)

## 2. Connect Techstream

1. Install the Windows J2534 driver from MeatPi's official firmware release. The guide currently names `wican_j2534_setup_1.5.0.exe`. Select **USB network mode** in its setup. [MeatPi driver instructions](https://docs.meatpi.com/wican-pro/send-data/j2534/), [official releases](https://github.com/meatpiHQ/wican-fw/releases)
2. In GTS+, go to **GTS+ Settings → VIM Select**. In legacy Techstream, go to **Setup → VIM Select**. Select **WiCAN**. Then select **Connect to Vehicle**, check whether the truck identifies as Tundra or Tundra HEV, and confirm any equipment options. Open **System Select**. Toyota's installation instructions demonstrate the workflow with a Mongoose VIM. The WiCAN pairing still needs verification on this truck. [GTS+ FAQ](https://techinfo.toyota.com/techInfoPortal/staticcontent/en/techinfo/html/prelogin/docs/tslfaqtinfo.pdf), [legacy Techstream quick start](https://techinfo.toyota.com/techInfoPortal/staticcontent/en/techinfo/html/prelogin/docs/tslquickstarttinfo.pdf)
3. On WiCAN's **J2534** status card, look for **client connected** and increasing TX/RX counters. Then open a powertrain **Data List** and confirm it returns a plausible reading with the ignition on. A live reading confirms the path from the Windows tool through WiCAN to an ECU. [MeatPi J2534 troubleshooting](https://docs.meatpi.com/wican-pro/send-data/j2534/)

| Symptom | Check |
| --- | --- |
| WiCAN page opens in Windows but WiCAN is missing from VIM Select | Close and relaunch Techstream after installing the driver. Verify the MeatPi installer completed and selected USB network mode. |
| WiCAN is listed but the status card never reports a client | Check J2534 is enabled and that the driver is pointed at the USB link. Close other scan apps and sessions. |
| Client connects but every ECU read times out | Check the full build date. MeatPi documents a J2534 ISO 15765 layout problem on builds before October 20, 2026. Check that the truck and WiCAN are awake. Identify the reported bus rate before changing any CAN setting. |
| Powertrain reads work but a body module is unavailable | Record the module and result. This can be a vehicle option, module availability, or a diagnostic-interface limitation. |

## 3. Verify four types of status

In **System Select**, open one module at a time and use **Data List**. Operate the physical switches normally. Record the exact labels actually displayed, since the labels below describe what to look for. Toyota's 2023 Tundra HEV example shows Main Body, Air Conditioner and Driver Seat as separate systems. [Toyota GTS+ System Select example](https://static.nhtsa.gov/odi/tsbs/2023/MC-10238157-9999.pdf#page=9)

| Status | Where to look | Test and what to record |
| --- | --- | --- |
| Door lock position | **Main Body**, then individual door systems if present | Lock → unlock → lock with the doors shut. Look for a value that stays changed after releasing the button. With the doors unlocked, open and close a door separately to distinguish lock state from ajar state. Record whether the value represents one door, all doors, or a switch input. |
| HVAC | **Air Conditioner** | Change one item at a time. Check HVAC power, driver/passenger setpoint, fan level, and cabin temperature. Record whether each value is an input, a requested setting, or a measured value. Confirm both zones separately if the truck allows independent setpoints. |
| Front and rear defrost | **Air Conditioner**, then **Main Body** if applicable | Test front windshield defog and rear window defog separately, off → on → off. Record whether the row is the switch, the commanded state, or output feedback. Check heated wiper separately if fitted. |
| Driver and passenger seat heaters | **Air Conditioner**, **Driver Seat**, and any separate passenger or seat-climate system shown | Change one seat at a time through its available levels and back off. Record whether the row tracks the button, a persistent selected level, or actual heater feedback. Keep the other seat off to check that the signal is side-specific. |

For each result, capture **module → exact row label → observed values → ignition state**. If needed to identify a documented read, the MeatPi **WiCAN J2534 driver log** records requests and replies. Note the timestamp, focus on one Data List item where the UI permits it, and keep a short, sanitized excerpt of only that read and response. A grouped reply or a row that depends on the Techstream session may need additional evidence before it can be read independently. [MeatPi driver log](https://docs.meatpi.com/wican-pro/send-data/j2534/)

## 4. Verify a Home Assistant sensor

1. Disconnect Techstream. Exclusive bus mode releases AutoPID when the tool disconnects. Turn off J2534 after collecting the diagnostic observations.
2. With the truck awake, add **one** verified read under **Automate → Parameters → Custom PIDs**. Use the documented request, expected responding ECU, and a decode derived from the observed replies. Use **Test** to verify both states again without Techstream. Apply the configuration after it passes. A Techstream row is a candidate until the standalone read reproduces its value. [WiCAN v6 AutoPID](https://docs.meatpi.com/wican-pro/vehicle-data/autopid/)
3. On the same LAN, add the WiCAN integration through HACS and **Settings → Devices & services** in Home Assistant, or reload it if already installed. Verify the new sensor in Home Assistant while operating the same physical control. WiCAN pushes the configured parameters over a local webhook. [WiCAN Home Assistant integration](https://docs.meatpi.com/wican-pro/send-data/home-assistant/)
4. Shut the truck down normally and let WiCAN sleep. Verify when that sensor stops updating, how it appears in Home Assistant, and whether it resumes after the truck wakes. Treat a value with `wican_data_stale: true` as **last seen**. If the sensor only works while awake, label it accordingly. Compare per-parameter age on WiCAN when the device is connected but the ECU is quiet. [WiCAN sleep behavior](https://docs.meatpi.com/wican-pro/power/sleep-and-wake/), [Home Assistant cache behavior](https://docs.meatpi.com/wican-pro/send-data/home-assistant/)

The first checkpoint to report back is the **full v6 build**, whether the USB page opened in Windows, and whether the J2534 card showed **client connected**. The first vehicle result to test is a persistent door-lock row in **Main Body → Data List**.
