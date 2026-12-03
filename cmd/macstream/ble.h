#pragma once

// Bluetooth LE serial link to an ELM327 adapter (Veepeak OBDCheck BLE). Blocking; call off the
// main thread. Strings returned through out-parameters are malloc'd; the caller frees them.
int ble_open(const char *filter, char **name, char **error);
int ble_command(const char *line, long timeout_ms, char **reply, char **error);
void ble_close(void);
