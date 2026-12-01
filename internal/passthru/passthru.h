#pragma once

#include <stddef.h>
#include <stdint.h>

typedef struct Driver Driver;
Driver *pt_open(const char *path, const char *port, int kwp, char *error, size_t capacity);
void pt_close(Driver *driver);
long pt_filter(Driver *driver, uint32_t request, uint32_t response);
long pt_prepare_kwp(Driver *driver, uint8_t address);
long pt_clear_rx(Driver *driver);
long pt_write(Driver *driver, const uint8_t *data, size_t length);
long pt_read(Driver *driver, uint8_t *data, size_t *length, unsigned long timeout_ms);
