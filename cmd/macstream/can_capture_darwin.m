#import <Foundation/Foundation.h>
#include <string.h>
#import "can_capture.h"

long capture_usb_can(int seconds, char *data, size_t capacity) {
    @autoreleasepool {
        NSURL *url = [NSURL URLWithString:@"ws://192.168.82.1/ws/can"];
        NSURLSession *session = [NSURLSession sessionWithConfiguration:NSURLSessionConfiguration.ephemeralSessionConfiguration];
        NSURLSessionWebSocketTask *socket = [session webSocketTaskWithURL:url];
        dispatch_time_t deadline = dispatch_time(DISPATCH_TIME_NOW, (int64_t)seconds * NSEC_PER_SEC);
        size_t used = 0;
        long result = 0;
        [socket resume];
        for (;;) {
            @autoreleasepool {
                dispatch_semaphore_t done = dispatch_semaphore_create(0);
                __block NSData *chunk;
                [socket receiveMessageWithCompletionHandler:^(NSURLSessionWebSocketMessage *message, NSError *error) {
                    if (!error) chunk = message.data ?: [message.string dataUsingEncoding:NSUTF8StringEncoding];
                    dispatch_semaphore_signal(done);
                }];
                if (dispatch_semaphore_wait(done, deadline) != 0) break;
                if (!chunk) { result = -1; break; }
                if (chunk.length >= capacity - used) { result = -2; break; }
                memcpy(data + used, chunk.bytes, chunk.length);
                used += chunk.length;
                data[used++] = '\n';
            }
        }
        [socket cancelWithCloseCode:NSURLSessionWebSocketCloseCodeNormalClosure reason:nil];
        [session invalidateAndCancel];
        return result < 0 ? result : (long)used;
    }
}
