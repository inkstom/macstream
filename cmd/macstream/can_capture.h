#pragma once

#include <stddef.h>

long capture_can(const char *host, int seconds, char *data, size_t capacity);
