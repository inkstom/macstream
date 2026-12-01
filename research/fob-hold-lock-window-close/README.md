# Factory fob hold-Lock window closing

**Status** — Deferred on November 30, 2026. Revisit after the fifth subsequent user question in the MacStream chat.

## Vehicle and goal

On the 2023 Toyota Tundra Limited CrewMax 4×4, detect an accepted hold of the factory fob’s Lock button with the ignition off and request the same window-close behavior as the driver’s metal key. Preserve Toyota’s jam protection and verify the effect of releasing the button.

## Evidence

- MacStream enabled metal-key window closing (`0x224A`) over WiCAN USB. The setting persisted through an ignition cycle. With the ignition off, turning and holding the metal key toward Lock closed one partially open side window. Jam protection itself was not challenged in that test.
- The fob-close preference (`0x224C`) returned `0x31` in both default and extended diagnostic sessions. Fob-open (`0x224D`) returned `01` in the extended session.
- During an 83-second receive-only OBD capture, the fob tap locked the truck. The tap and roughly three-second hold produced no new payload variant on either observed CAN ID, `0x45A` or `0x4E0`.
- The door-lock drawing routes the roof receiver’s `DATA` signal to the Certification ECU. It shows no discrete Lock-hold output. The wiring alone gives no indication of button duration or which messages the ECU accepted. [Door-lock wiring diagram](<../../../../Downloads/2023-tundra-wiring-diagrams/power door locks/PowerDoorLocksCircuit.pdf>)
- The driver’s door lock assembly feeds the Main Body ECU. The window schematic shows separate regulator controllers. An isolated, normally open interface to the verified lock-cylinder input is a candidate for requesting the factory close path. No interface was installed or tested. [Power-window wiring diagram](<../../../../Downloads/2023-tundra-wiring-diagrams/power windows/PowerWindowsCircuit.pdf>)
- Toyota’s window-up Active Test disables jam protection. Keep it out of the automation design. [Toyota window-motor service procedure](https://lemon.dogeware.me/Toyota/2023/Tundra%20TRD%20Pro/Repair%20and%20Diagnosis%20%28Single%20Page%29/Body%20%26%20Frame/Windows/Power%20Window%20Control%20System%20-%20Diagnostic%20Codes%20%26%20Symptom%20Tests/Power%20Window%20Control%20System/DTC%20B2311%3A%20Power%20Window%20Motor%20Malfunction%20%5B05%2F2022%20-%20%5D/Procedure/)

## When work resumes

1. Look for a supported interface that reports an accepted fob Lock hold and release while the truck is parked with the ignition off. Start with read-only observation. A lock-position change or RF activity alone cannot qualify as the trigger.
2. If there is a reliable trigger, have the factory lock-cylinder input and an electrically isolated interface verified. Any controller should release the input on loss of power, loss of the trigger, or a fault.
3. Verify that the factory close stops on release and that jam protection remains effective using an appropriate supervised test. Establish parked wake and standby behavior before considering Home Assistant or an onboard rule.

See also the [MacStream Techstream inventory](../../TUNDRA_TECHSTREAM_INVENTORY.md).
