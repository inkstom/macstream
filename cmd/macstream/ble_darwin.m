#import <CoreBluetooth/CoreBluetooth.h>
#include <stdlib.h>
#include <string.h>
#import "ble.h"

// One adapter at a time. CoreBluetooth calls back on `queue`; the Go diagnostics thread blocks on
// `done` until the callback for the current step signals it.
@interface MSBLE : NSObject <CBCentralManagerDelegate, CBPeripheralDelegate>
@property dispatch_queue_t queue;
@property CBCentralManager *central;
@property CBPeripheral *peripheral;
@property CBCharacteristic *rx, *tx;
@property NSString *filter, *found, *reply, *error;
@property NSInteger rssi, pendingServices;
@property NSMutableData *buffer;
@property dispatch_semaphore_t done;
@end

static MSBLE *current;

static char *Copy(NSString *text) { return strdup((text ?: @"").UTF8String); }

@implementation MSBLE

- (BOOL)wait:(double)seconds {
    return dispatch_semaphore_wait(self.done, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(seconds * NSEC_PER_SEC))) == 0;
}

- (void)fail:(NSString *)message {
    if (!self.error) self.error = message;
    dispatch_semaphore_signal(self.done);
}

- (void)centralManagerDidUpdateState:(CBCentralManager *)central {
    if (central.state != CBManagerStateUnknown && central.state != CBManagerStateResetting) dispatch_semaphore_signal(self.done);
}

- (void)centralManager:(CBCentralManager *)central didDiscoverPeripheral:(CBPeripheral *)peripheral
     advertisementData:(NSDictionary *)data RSSI:(NSNumber *)RSSI {
    NSString *name = data[CBAdvertisementDataLocalNameKey] ?: peripheral.name;
    if (!name.length || RSSI.integerValue == 127) return;
    BOOL match = self.filter.length
        ? [name rangeOfString:self.filter options:NSCaseInsensitiveSearch].location != NSNotFound
        : [name rangeOfString:@"veepeak|obd|vlink|elm|ble" options:NSRegularExpressionSearch | NSCaseInsensitiveSearch].location != NSNotFound;
    if (match && (!self.peripheral || RSSI.integerValue > self.rssi)) {
        self.peripheral = peripheral;
        self.found = name;
        self.rssi = RSSI.integerValue;
    }
}

- (void)centralManager:(CBCentralManager *)central didConnectPeripheral:(CBPeripheral *)peripheral {
    [peripheral discoverServices:nil];
}

- (void)centralManager:(CBCentralManager *)central didFailToConnectPeripheral:(CBPeripheral *)peripheral error:(NSError *)error {
    [self fail:[@"Could not connect: " stringByAppendingString:error.localizedDescription ?: @"unknown error"]];
}

- (void)centralManager:(CBCentralManager *)central didDisconnectPeripheral:(CBPeripheral *)peripheral error:(NSError *)error {
    if (peripheral != self.peripheral) return;
    self.rx = self.tx = nil;
    [self fail:@"Bluetooth adapter disconnected"];
}

- (void)peripheral:(CBPeripheral *)peripheral didDiscoverServices:(NSError *)error {
    if (error || peripheral.services.count == 0) return [self fail:@"No Bluetooth services found"];
    self.pendingServices = peripheral.services.count;
    for (CBService *service in peripheral.services) [peripheral discoverCharacteristics:nil forService:service];
}

- (void)peripheral:(CBPeripheral *)peripheral didDiscoverCharacteristicsForService:(CBService *)service error:(NSError *)error {
    if (--self.pendingServices > 0) return;
    // Vendors use FFF0, FFE0 or 18F0 serial services; fall back to any service with notify + write.
    NSMutableArray<CBService *> *services = [NSMutableArray array];
    for (NSString *uuid in @[@"FFF0", @"FFE0", @"18F0"]) {
        for (CBService *s in peripheral.services) if ([s.UUID.UUIDString isEqualToString:uuid]) [services addObject:s];
    }
    [services addObjectsFromArray:peripheral.services];
    for (CBService *s in services) {
        CBCharacteristic *rx = nil, *tx = nil;
        for (CBCharacteristic *c in s.characteristics) {
            if (!rx && (c.properties & (CBCharacteristicPropertyNotify | CBCharacteristicPropertyIndicate))) rx = c;
            if (!tx && (c.properties & (CBCharacteristicPropertyWrite | CBCharacteristicPropertyWriteWithoutResponse))) tx = c;
        }
        if (rx && tx) {
            self.rx = rx;
            self.tx = tx;
            [peripheral setNotifyValue:YES forCharacteristic:rx];
            return;
        }
    }
    [self fail:@"No serial characteristics. Is this an OBD adapter?"];
}

- (void)peripheral:(CBPeripheral *)peripheral didUpdateNotificationStateForCharacteristic:(CBCharacteristic *)c error:(NSError *)error {
    if (error) return [self fail:[@"Bluetooth notify failed: " stringByAppendingString:error.localizedDescription]];
    dispatch_semaphore_signal(self.done);
}

- (void)peripheral:(CBPeripheral *)peripheral didUpdateValueForCharacteristic:(CBCharacteristic *)c error:(NSError *)error {
    if (c != self.rx || !c.value || !self.buffer) return;
    [self.buffer appendData:c.value];
    NSRange prompt = [self.buffer rangeOfData:[NSData dataWithBytes:">" length:1] options:0 range:NSMakeRange(0, self.buffer.length)];
    if (prompt.location == NSNotFound) return;
    self.reply = [[NSString alloc] initWithData:[self.buffer subdataWithRange:NSMakeRange(0, prompt.location)] encoding:NSASCIIStringEncoding];
    self.buffer = nil;
    dispatch_semaphore_signal(self.done);
}

@end

int ble_open(const char *filter, char **name, char **error) {
    @autoreleasepool {
        ble_close();
        MSBLE *ble = [MSBLE new];
        ble.queue = dispatch_queue_create("macstream.ble", DISPATCH_QUEUE_SERIAL);
        ble.done = dispatch_semaphore_create(0);
        ble.filter = [NSString stringWithUTF8String:filter];
        ble.central = [[CBCentralManager alloc] initWithDelegate:ble queue:ble.queue];
        current = ble;
        NSString *message = nil;
        if (![ble wait:5] || ble.central.state != CBManagerStatePoweredOn) {
            message = ble.central.state == CBManagerStateUnauthorized ? @"Bluetooth permission denied. Allow MacStream in System Settings → Privacy & Security → Bluetooth."
                : ble.central.state == CBManagerStatePoweredOff ? @"Bluetooth is off" : @"Bluetooth LE is unavailable";
        } else {
            dispatch_sync(ble.queue, ^{ [ble.central scanForPeripheralsWithServices:nil options:nil]; });
            [NSThread sleepForTimeInterval:6];
            dispatch_sync(ble.queue, ^{ [ble.central stopScan]; });
            if (!ble.peripheral) {
                message = ble.filter.length ? [NSString stringWithFormat:@"No Bluetooth adapter named like “%@” found", ble.filter]
                    : @"No OBD adapter found. Plug it in, turn the ignition on, and close other OBD apps.";
            } else {
                dispatch_sync(ble.queue, ^{
                    ble.peripheral.delegate = ble;
                    [ble.central connectPeripheral:ble.peripheral options:nil];
                });
                if (![ble wait:15]) message = @"Bluetooth connection timed out";
                else if (ble.error) message = ble.error;
            }
        }
        if (message) {
            *error = Copy(message);
            ble_close();
            return -1;
        }
        *name = Copy(ble.found);
        return 0;
    }
}

int ble_command(const char *line, long timeout_ms, char **reply, char **error) {
    @autoreleasepool {
        MSBLE *ble = current;
        if (!ble) {
            *error = Copy(@"Bluetooth adapter not connected");
            return -1;
        }
        __block NSString *message = nil;
        NSData *data = [[NSString stringWithFormat:@"%s\r", line] dataUsingEncoding:NSASCIIStringEncoding];
        dispatch_sync(ble.queue, ^{
            CBPeripheral *p = ble.peripheral;
            if (!p || p.state != CBPeripheralStateConnected || !ble.tx) {
                message = ble.error ?: @"Bluetooth adapter not connected";
                return;
            }
            while (dispatch_semaphore_wait(ble.done, DISPATCH_TIME_NOW) == 0) {}  // drop stale signals
            ble.buffer = [NSMutableData data];
            ble.reply = nil;
            CBCharacteristicWriteType type = (ble.tx.properties & CBCharacteristicPropertyWriteWithoutResponse)
                ? CBCharacteristicWriteWithoutResponse : CBCharacteristicWriteWithResponse;
            NSUInteger chunk = MAX(1, [p maximumWriteValueLengthForType:type]);
            for (NSUInteger start = 0; start < data.length; start += chunk) {
                [p writeValue:[data subdataWithRange:NSMakeRange(start, MIN(chunk, data.length - start))] forCharacteristic:ble.tx type:type];
            }
        });
        if (!message && ![ble wait:timeout_ms / 1000.0]) message = @"no ECU response";
        __block NSString *text = nil;
        dispatch_sync(ble.queue, ^{ text = ble.reply; if (!text && !message) message = ble.error; ble.buffer = nil; });
        if (message || !text) {
            *error = Copy(message ?: @"Bluetooth adapter disconnected");
            return -1;
        }
        *reply = Copy(text);
        return 0;
    }
}

void ble_close(void) {
    @autoreleasepool {
        MSBLE *ble = current;
        current = nil;
        if (!ble) return;
        dispatch_sync(ble.queue, ^{
            if (ble.peripheral) [ble.central cancelPeripheralConnection:ble.peripheral];
            ble.central.delegate = nil;
        });
    }
}
