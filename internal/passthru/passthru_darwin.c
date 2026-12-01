#include "passthru.h"
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

struct Driver {
    void *library, *open, *close, *connect, *disconnect, *filter, *ioctl, *write, *read;
    unsigned long device, channel, protocol;
    int kwp, opened, connected;
};

// libMVCI uses uint32_t members. openport-j2534 uses the host's unsigned long.
#define DEFINE_ABI(suffix, Word) \
    typedef struct { \
        Word protocol, status, flags, timestamp, size, extra; \
        uint8_t data[4128]; \
    } Message##suffix; \
    static long open##suffix(Driver *d, const char *port) { \
        Word id = 0; \
        long rc = ((long (*)(const void *, Word *))d->open)(port, &id); \
        d->device = id; \
        return rc; \
    } \
    static long connect##suffix(Driver *d, Word flags, Word rate) { \
        Word id = 0; \
        long rc = ((long (*)(Word, Word, Word, Word, Word *))d->connect)( \
            d->device, d->protocol, flags, rate, &id); \
        d->channel = id; \
        return rc; \
    } \
    static void close##suffix(Driver *d) { \
        if (d->connected) ((long (*)(Word))d->disconnect)(d->channel); \
        if (d->opened) ((long (*)(Word))d->close)(d->device); \
    } \
    static long ioctl##suffix(Driver *d, Word code, void *in, void *out) { \
        return ((long (*)(Word, Word, void *, void *))d->ioctl)(d->channel, code, in, out); \
    } \
    static long filter##suffix(Driver *d, Word kind, Message##suffix *mask, \
                               Message##suffix *pattern, Message##suffix *flow) { \
        Word id = 0; \
        return ((long (*)(Word, Word, Message##suffix *, Message##suffix *, \
                          Message##suffix *, Word *))d->filter)(d->channel, kind, mask, pattern, flow, &id); \
    } \
    static long write##suffix(Driver *d, const uint8_t *data, size_t size) { \
        Message##suffix message = {.protocol = d->protocol, .flags = d->kwp ? 0 : 0x40, .size = size}; \
        if (size > sizeof(message.data)) return 0x0A; \
        memcpy(message.data, data, size); \
        Word count = 1; \
        long rc = ((long (*)(Word, Message##suffix *, Word *, Word))d->write)( \
            d->channel, &message, &count, 750); \
        return !rc && count != 1 ? 0x09 : rc; \
    } \
    static long read##suffix(Driver *d, uint8_t *data, size_t *size, Word timeout) { \
        Message##suffix message = {0}; \
        Word count = 1; \
        long rc = ((long (*)(Word, Message##suffix *, Word *, Word))d->read)( \
            d->channel, &message, &count, timeout); \
        if (rc && rc != 0x09 && rc != 0x10) return rc; \
        /* Ignore TX echoes and ISO-TP start-of-message indications. */ \
        if (count != 1 || !message.size || (message.status & 0x1F)) { *size = 0; return 0x10; } \
        if (message.protocol != d->protocol || message.size > sizeof(message.data)) return 0x0A; \
        Word end = message.extra ? message.extra : message.size; \
        if (end > message.size || end > *size) return 0x0A; \
        memcpy(data, message.data, end); \
        *size = end; \
        return 0; \
    }

DEFINE_ABI(32, uint32_t)
DEFINE_ABI(native, unsigned long)

void pt_close(Driver *d) {
    if (!d) return;
    if (d->kwp) close32(d); else closenative(d);
    if (d->library) dlclose(d->library);
    free(d);
}

Driver *pt_open(const char *path, const char *port, int kwp, char *error, size_t capacity) {
    Driver *d = calloc(1, sizeof(*d));
    if (!d) { snprintf(error, capacity, "Out of memory"); return NULL; }
    d->kwp = kwp;
    d->protocol = kwp ? 4 : 6;
    d->library = dlopen(path, RTLD_NOW | RTLD_LOCAL | RTLD_FIRST);
    if (!d->library) { snprintf(error, capacity, "%s", dlerror()); goto fail; }

    struct { const char *name; void **symbol; } exports[] = {
        {"PassThruOpen", &d->open}, {"PassThruClose", &d->close},
        {"PassThruConnect", &d->connect}, {"PassThruDisconnect", &d->disconnect},
        {"PassThruStartMsgFilter", &d->filter}, {"PassThruIoctl", &d->ioctl},
        {"PassThruReadMsgs", &d->read}, {"PassThruWriteMsgs", &d->write},
    };
    for (size_t i = 0; i < sizeof(exports) / sizeof(*exports); i++) {
        *exports[i].symbol = dlsym(d->library, exports[i].name);
        if (!*exports[i].symbol) { snprintf(error, capacity, "Missing %s", exports[i].name); goto fail; }
    }

    long rc = kwp ? open32(d, port) : opennative(d, NULL);
    if (rc) { snprintf(error, capacity, "PassThruOpen failed (0x%lX). Check the adapter and port.", rc); goto fail; }
    d->opened = 1;
    rc = kwp ? connect32(d, 0x1000, 10400) : connectnative(d, 0, 500000);
    if (rc) { snprintf(error, capacity, "PassThruConnect failed (0x%lX)", rc); goto fail; }
    d->connected = 1;
    return d;

fail:
    pt_close(d);
    return NULL;
}

static Messagenative canID(uint32_t id) {
    return (Messagenative){.protocol = 6, .flags = 0x40, .size = 4,
        .data = {id >> 24, id >> 16, id >> 8, id}};
}

long pt_filter(Driver *d, uint32_t request, uint32_t response) {
    Messagenative mask = canID(0xFFFFFFFF), pattern = canID(response), flow = canID(request);
    return filternative(d, 3, &mask, &pattern, &flow);
}

long pt_prepare_kwp(Driver *d, uint8_t address) {
    static const uint32_t timing[][2] = {
        {1, 9600}, {7, 40}, {10, 10}, {11, 10}, {19, 300}, {20, 35},
        {21, 50}, {14, 25}, {15, 20}, {16, 20}, {17, 25}, {18, 10},
    };
    struct { uint32_t count; const uint32_t (*values)[2]; } config = {12, timing};
    for (int top = 0xC0; top > 0; top -= 0x40) {
        Message32 mask = {.protocol = 4, .size = 1, .data = {0xC0}};
        Message32 pattern = {.protocol = 4, .size = 1, .data = {top}};
        long rc = filter32(d, 1, &mask, &pattern, NULL);
        if (rc) return rc;
    }
    long rc = ioctl32(d, 2, &config, NULL);
    if (rc) return rc;
    rc = ioctl32(d, 9, NULL, NULL);
    if (rc) return rc;
    Message32 request = {.protocol = 4, .size = 4, .data = {0x81, address, 0xF0, 0x81}};
    Message32 response = {0};
    rc = ioctl32(d, 5, &request, &response);
    return !rc && !response.size ? 0x09 : rc;
}

long pt_clear_rx(Driver *d) {
    return d->kwp ? ioctl32(d, 8, NULL, NULL) : ioctlnative(d, 8, NULL, NULL);
}

long pt_write(Driver *d, const uint8_t *data, size_t length) {
    if (!d->kwp) return writenative(d, data, length);
    // libMVCI uses CLEAR_PERIODIC_MSGS to arm the next K-line exchange.
    long rc = ioctl32(d, 9, NULL, NULL);
    return rc ? rc : write32(d, data, length);
}

long pt_read(Driver *d, uint8_t *data, size_t *length, unsigned long timeout_ms) {
    return d->kwp ? read32(d, data, length, (uint32_t)timeout_ms) : readnative(d, data, length, timeout_ms);
}
