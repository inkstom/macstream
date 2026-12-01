#include <stdint.h>
#include <string.h>

#if KWP
typedef uint32_t Word;
#define PROTOCOL 4
#else
typedef unsigned long Word;
#define PROTOCOL 6
#endif

typedef struct {
    Word protocol, status, flags, timestamp, size, extra;
    uint8_t data[4128];
} Msg;

static int filters, ready, armed, reads;

long PassThruOpen(const void *name, Word *device) {
    if (KWP && (!name || strcmp(name, "/dev/cu.test") != 0)) return 8;
    *device = 1;
    return 0;
}

long PassThruConnect(Word device, Word protocol, Word flags, Word baud, Word *channel) {
    if (device != 1 || protocol != PROTOCOL || baud != (KWP ? 10400 : 500000) || flags != (KWP ? 0x1000 : 0)) return 3;
    *channel = 2;
    return 0;
}

long PassThruClose(Word device) { return device != 1; }
long PassThruDisconnect(Word channel) { return channel != 2; }

long PassThruStartMsgFilter(Word channel, Word kind, const Msg *mask, const Msg *pattern, const Msg *flow, Word *filter) {
    if (channel != 2 || kind != (KWP ? 1 : 3) || mask->protocol != PROTOCOL) return 3;
    if (KWP) {
        if (flow || mask->size != 1 || mask->data[0] != 0xC0 || !pattern->data[0]) return 10;
    } else if (!flow || pattern->size != 4 || pattern->data[3] != 0xE8 || flow->data[3] != 0xE0) {
        return 10;
    }
    *filter = ++filters;
    return 0;
}

long PassThruIoctl(Word channel, Word code, void *input, void *output) {
    if (channel != 2) return 2;
    if (code == 2) return input && *(uint32_t *)input == 12 ? 0 : 5;
    if (code == 9) armed = 1;
    if (code == 5) {
        Msg *request = input;
        if (!armed || filters != 3 || request->size != 4 || memcmp(request->data, "\x81\x19\xf0\x81", 4)) return 10;
        ((Msg *)output)->size = 1;
        ready = 1;
        armed = 0;
    }
    return 0;
}

long PassThruWriteMsgs(Word channel, const Msg *message, Word *count, Word timeout) {
    const uint8_t kwp[] = {0x82, 0x19, 0xF0, 0x01, 0x0C};
    const uint8_t can[] = {0, 0, 0x07, 0xE0, 0x01, 0x0C};
    if (channel != 2 || *count != 1 || !timeout || message->protocol != PROTOCOL) return 10;
    if (KWP && (!ready || !armed || message->size != sizeof(kwp) || memcmp(message->data, kwp, sizeof(kwp)))) return 10;
    if (!KWP && (filters != 1 || message->flags != 0x40 || message->size != sizeof(can) || memcmp(message->data, can, sizeof(can)))) return 10;
    armed = 0;
    reads = 0;
    return 0;
}

long PassThruReadMsgs(Word channel, Msg *message, Word *count, Word timeout) {
    const uint8_t kwp[] = {0x84, 0xF0, 0x19, 0x41, 0x0C, 0x1A, 0xF8};
    const uint8_t can[] = {0, 0, 0x07, 0xE8, 0x41, 0x0C, 0x1A, 0xF8};
    if (channel != 2 || *count != 1 || !timeout) return 10;
    message->protocol = PROTOCOL;
    message->size = KWP ? sizeof(kwp) : sizeof(can);
    memcpy(message->data, KWP ? kwp : can, message->size);
    if (reads++ == 0) message->status = 2;
    return 0;
}
