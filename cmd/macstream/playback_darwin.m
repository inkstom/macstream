#import <AppKit/AppKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import "_cgo_export.h"
#import "ui.h"

static NSDictionary *RecordingPage(char *json) {
    NSData *data = [NSData dataWithBytesNoCopy:json length:strlen(json) freeWhenDone:YES];
    return [NSJSONSerialization JSONObjectWithData:data options:0 error:NULL];
}

// The sheet owns one Go recording. No adapters or saved sessions are opened here.
@interface RecordingSheet : NSObject <NSTableViewDataSource>
@property uintptr_t handle;
@property NSWindow *window;
@property NSPopUpButton *captures, *flags;
@property NSButton *back, *play, *next;
@property NSTextField *position;
@property NSSlider *slider;
@property NSTableView *table;
@property NSArray<NSDictionary *> *rows;
@property NSTimer *timer;
@property NSInteger delay;
@property BOOL report;
@end

@implementation RecordingSheet
- (void)show:(NSArray<NSString *> *)titles file:(NSString *)file parent:(NSWindow *)parent {
    self.window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 800, 454)
        styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:NO];
    NSTextField *title = [NSTextField labelWithString:[@"Offline review   ·   " stringByAppendingString:file]];
    title.font = [NSFont systemFontOfSize:17 weight:NSFontWeightSemibold];
    title.lineBreakMode = NSLineBreakByTruncatingMiddle;

    self.captures = [NSPopUpButton new];
    self.captures.accessibilityLabel = @"Recording";
    self.captures.target = self;
    self.captures.action = @selector(selectCapture:);
    for (NSString *name in titles) {
        // Pop-up buttons normally collapse duplicate titles.
        [self.captures addItemWithTitle:[NSString stringWithFormat:@"%ld. %@", (long)self.captures.numberOfItems + 1, name]];
    }
    [self.captures selectItemAtIndex:0];
    self.flags = [NSPopUpButton new];
    self.flags.accessibilityLabel = @"Recording flags";
    self.flags.target = self;
    self.flags.action = @selector(selectFlag:);
    [self.flags.widthAnchor constraintEqualToConstant:230].active = YES;
    [self.captures setContentHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSStackView *choices = [NSStackView stackViewWithViews:@[self.captures, self.flags]];

    self.table = [NSTableView new];
    self.table.accessibilityLabel = @"Recorded signals";
    self.table.dataSource = self;
    self.table.usesAlternatingRowBackgroundColors = YES;
    self.table.rowHeight = 24;
    self.table.columnAutoresizingStyle = NSTableViewUniformColumnAutoresizingStyle;
    NSScrollView *scroll = [NSScrollView new];
    scroll.documentView = self.table;
    scroll.hasVerticalScroller = YES;
    scroll.hasHorizontalScroller = YES;
    scroll.borderType = NSBezelBorder;

    self.position = [NSTextField labelWithString:@""];
    self.position.font = [NSFont monospacedDigitSystemFontOfSize:12 weight:NSFontWeightRegular];
    self.position.lineBreakMode = NSLineBreakByTruncatingTail;
    self.back = [NSButton buttonWithTitle:@"Previous" target:self action:@selector(step:)];
    self.play = [NSButton buttonWithTitle:@"Play" target:self action:@selector(toggle:)];
    [self.play.widthAnchor constraintEqualToConstant:72].active = YES;
    self.next = [NSButton buttonWithTitle:@"Next" target:self action:@selector(step:)];
    self.slider = [NSSlider sliderWithValue:0 minValue:0 maxValue:1 target:self action:@selector(step:)];
    self.slider.accessibilityLabel = @"Playback position";
    self.slider.continuous = YES;
    [self.slider setContentHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSButton *done = [NSButton buttonWithTitle:@"Done" target:self action:@selector(close:)];
    done.keyEquivalent = @"\e";
    NSStackView *controls = [NSStackView stackViewWithViews:@[self.back, self.play, self.next, self.slider, done]];
    NSStackView *stack = [NSStackView stackViewWithViews:@[title, choices, scroll, self.position, controls]];
    stack.orientation = NSUserInterfaceLayoutOrientationVertical;
    stack.alignment = NSLayoutAttributeLeading;
    stack.spacing = 12;
    stack.translatesAutoresizingMaskIntoConstraints = NO;
    NSView *content = self.window.contentView;
    [content addSubview:stack];
    for (NSView *view in stack.arrangedSubviews) {
        [view.widthAnchor constraintEqualToAnchor:stack.widthAnchor].active = YES;
        [view setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    }
    [NSLayoutConstraint activateConstraints:@[
        [stack.leadingAnchor constraintEqualToAnchor:content.leadingAnchor constant:20],
        [stack.trailingAnchor constraintEqualToAnchor:content.trailingAnchor constant:-20],
        [stack.topAnchor constraintEqualToAnchor:content.topAnchor constant:18],
        [stack.bottomAnchor constraintEqualToAnchor:content.bottomAnchor constant:-18]
    ]];
    [self selectCapture:nil];
    [parent beginSheet:self.window completionHandler:^(NSModalResponse response) {
        [self pause];
        macstream_recording_close(self.handle);
        self.handle = 0;
    }];
}

- (void)close:(id)sender {
    [self pause];
    [self.window.sheetParent endSheet:self.window];
}

- (NSInteger)numberOfRowsInTableView:(NSTableView *)tableView { return self.rows.count; }

- (void)configureTable:(BOOL)report {
    if (self.table.numberOfColumns && self.report == report) return;
    self.rows = @[];
    [self.table reloadData];
    for (NSTableColumn *column in self.table.tableColumns.copy) [self.table removeTableColumn:column];
    self.report = report;
    self.table.accessibilityLabel = report ? @"Saved Health Check" : @"Recorded signals";
    self.flags.hidden = self.slider.hidden = self.back.hidden = self.next.hidden = self.play.hidden = report;
    NSArray *specs = report ?
        @[@[@"ECU", @"ECU", @52], @[@"Source", @"Source", @116], @[@"Code", @"Code", @68],
          @[@"Label", @"Description", @182], @[@"Detail", @"Detail", @136], @[@"Value", @"Value", @86]] :
        @[@[@"ECU", @"ECU", @82], @[@"Ordinal", @"Row", @44], @[@"Item", @"Item", @54],
          @[@"Label", @"Recorded signal", @175], @[@"Packet", @"Packet", @60],
          @[@"Tick", @"Tick (ms)", @96], @[@"Raw", @"Raw value", @105], @[@"Source", @"Bytes", @90]];
    for (NSArray *spec in specs) {
        NSTableColumn *column = [[NSTableColumn alloc] initWithIdentifier:spec[0]];
        column.title = spec[1];
        column.width = [spec[2] doubleValue];
        column.editable = NO;
        [self.table addTableColumn:column];
    }
}

- (id)tableView:(NSTableView *)table objectValueForTableColumn:(NSTableColumn *)column row:(NSInteger)index {
    NSDictionary *row = self.rows[index];
    NSString *key = column.identifier;
    if (self.report) return row[key];
    if ([key isEqual:@"ECU"]) return [NSString stringWithFormat:@"%d · %04d", [row[@"System"] intValue] + 1, [row[key] intValue]];
    if ([key isEqual:@"Ordinal"]) return @([row[key] intValue] + 1);
    if (row[key]) return row[key];
    NSDictionary *sample = row[@"Sample"];
    if (![sample isKindOfClass:NSDictionary.class]) return @"—";
    if ([key isEqual:@"Packet"]) return sample[@"packet_index"];
    if ([key isEqual:@"Tick"]) return sample[@"tick"];
    if ([key isEqual:@"Source"]) return sample[@"source_bytes"];
    return sample[@"status"] ?: sample[@"raw"];
}

- (void)displayIndex:(NSInteger)index flag:(NSInteger)flag {
    NSDictionary *page = RecordingPage(macstream_recording_page(self.handle, (int)self.captures.indexOfSelectedItem, (int)index, (int)flag));
    NSInteger count = [page[@"Count"] integerValue], selected = [page[@"Index"] integerValue];
    [self configureTable:page[@"Summary"] != nil];
    id rows = self.report ? page[@"Report"] : page[@"Rows"];
    self.rows = [rows isKindOfClass:NSArray.class] ? rows : @[];
    [self.table reloadData];
    if (self.report) {
        self.position.stringValue = page[@"Summary"];
        return;
    }
    self.slider.maxValue = MAX(1, count - 1);
    self.slider.integerValue = selected;
    self.delay = [page[@"DelayMS"] integerValue];
    self.back.enabled = selected > 0;
    self.next.enabled = selected + 1 < count;
    self.play.enabled = self.slider.enabled = count > 1;
    for (NSString *memo in page[@"Flags"]) {
        [self.flags addItemWithTitle:[NSString stringWithFormat:@"%ld. %@", (long)self.flags.numberOfItems, memo]];
    }
    self.flags.enabled = self.flags.numberOfItems > 1;
    if (flag < 0) [self.flags selectItemAtIndex:0];
    NSString *outside = [page[@"Outside"] isKindOfClass:NSArray.class] ?
        @"   ·   Flag outside some ECU clocks. Those cursors did not move." : @"";
    self.position.stringValue = page[@"Error"] ?: [NSString stringWithFormat:@"Step %ld of %ld   ·   Tick %@ ms%@",
        (long)selected + 1, (long)count, page[@"Tick"], outside];
}

- (void)selectCapture:(id)sender {
    [self pause];
    [self.flags removeAllItems];
    [self.flags addItemWithTitle:@"Jump to flag"];
    [self displayIndex:-1 flag:-1];
    [self.table scrollPoint:NSZeroPoint];
}

- (void)selectFlag:(id)sender {
    if (self.flags.indexOfSelectedItem < 1) return;
    [self pause];
    [self displayIndex:0 flag:self.flags.indexOfSelectedItem - 1];
}

- (void)step:(id)sender {
    [self pause];
    NSInteger offset = sender == self.back ? -1 : (sender == self.next ? 1 : 0);
    [self displayIndex:lround(self.slider.doubleValue) + offset flag:-1];
}

- (void)pause {
    [self.timer invalidate];
    self.timer = nil;
    self.play.title = @"Play";
}

- (void)schedule {
    if (!self.next.enabled) return [self pause];
    self.play.title = @"Pause";
    self.timer = [NSTimer scheduledTimerWithTimeInterval:MAX(0.016, self.delay / 1000.0) repeats:NO block:^(NSTimer *timer) {
        [self displayIndex:self.slider.integerValue + 1 flag:-1];
        [self schedule];
    }];
}

- (void)toggle:(id)sender {
    if (self.timer) return [self pause];
    if (!self.next.enabled) [self displayIndex:0 flag:-1];
    [self schedule];
}
@end

void OpenRecording(NSWindow *parent, NSButton *button) {
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.allowedContentTypes = @[[UTType typeWithFilenameExtension:@"tse"]];
    panel.message = @"Review a Techstream recording or Health Check offline.";
    [panel beginSheetModalForWindow:parent completionHandler:^(NSModalResponse response) {
        if (response != NSModalResponseOK) return;
        NSURL *url = panel.URL;
        button.enabled = NO;
        dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
            uintptr_t handle = 0;
            NSDictionary *page = RecordingPage(macstream_recording_open((char *)url.fileSystemRepresentation, &handle));
            dispatch_async(dispatch_get_main_queue(), ^{
                button.enabled = YES;
                if (!handle) {
                    NSAlert *alert = [NSAlert new];
                    alert.messageText = @"Couldn’t open this event";
                    alert.informativeText = page[@"Error"] ?: @"Invalid event file.";
                    [alert beginSheetModalForWindow:parent completionHandler:nil];
                    return;
                }
                RecordingSheet *viewer = [RecordingSheet new];
                viewer.handle = handle;
                [viewer show:page[@"Titles"] file:url.lastPathComponent parent:parent];
            });
        });
    }];
}
