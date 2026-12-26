#import <AppKit/AppKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import "_cgo_export.h"
#import "ui.h"

static NSDictionary *RecordingPage(char *json) {
    NSData *data = [NSData dataWithBytesNoCopy:json length:strlen(json) freeWhenDone:YES];
    return [NSJSONSerialization JSONObjectWithData:data options:0 error:NULL];
}

@interface RecordingPlot : NSView
@property NSDictionary *trace;
@property NSString *caption;
@property double elapsed;
@property NSInteger stepIndex;
@property (copy) void (^seek)(int);
@end

@implementation RecordingPlot
- (NSRect)plotArea {
    return NSMakeRect(92, 19, NSWidth(self.bounds) - 105, NSHeight(self.bounds) - 46);
}

- (double)axisSpan {
    NSInteger steps = [self.trace[@"StepCount"] integerValue];
    return steps > 0 ? steps - 1 : [self.trace[@"DurationMS"] doubleValue];
}

- (void)moveToEvent:(NSEvent *)event {
    NSRect area = self.plotArea;
    NSPoint pt = [self convertPoint:event.locationInWindow fromView:nil];
    double fraction = (pt.x - NSMinX(area)) / MAX(1, NSWidth(area));
    if (self.trace && self.seek) self.seek((int)llround(MIN(1, MAX(0, fraction)) * self.axisSpan));
}
- (void)mouseDown:(NSEvent *)event { [self moveToEvent:event]; }
- (void)mouseDragged:(NSEvent *)event { [self moveToEvent:event]; }

- (void)drawRect:(NSRect)dirty {
    [super drawRect:dirty];
    NSRect area = self.plotArea;
    NSDictionary *axis = @{NSFontAttributeName: [NSFont monospacedDigitSystemFontOfSize:11 weight:NSFontWeightRegular],
                           NSForegroundColorAttributeName: NSColor.secondaryLabelColor};
    NSArray *points = self.trace[@"Points"];
    if (![points isKindOfClass:NSArray.class] || !points.count) {
        [@"Select a signal with numeric samples to graph its recording." drawAtPoint:NSMakePoint(0, NSMidY(area)) withAttributes:axis];
        return;
    }
    NSString *title = [NSString stringWithFormat:@"%@    ·    %@", self.caption, self.trace[@"Basis"]];
    [title drawInRect:NSMakeRect(0, NSHeight(self.bounds)-18, NSWidth(self.bounds), 18)
       withAttributes:@{NSFontAttributeName: [NSFont systemFontOfSize:12 weight:NSFontWeightSemibold],
                        NSForegroundColorAttributeName: NSColor.labelColor}];
    BOOL byStep = [self.trace[@"StepCount"] integerValue] > 0;
    double low = DBL_MAX, high = -DBL_MAX, duration = self.axisSpan;
    for (NSArray *point in points) {
        low = MIN(low, [point[1] doubleValue]);
        high = MAX(high, [point[1] doubleValue]);
    }
    if (low == high) { low -= 1; high += 1; }
    for (int i = 0; i <= 2; i++) {
        CGFloat y = NSMinY(area) + NSHeight(area) * i / 2;
        [NSColor.separatorColor setStroke];
        [NSBezierPath strokeLineFromPoint:NSMakePoint(NSMinX(area), y) toPoint:NSMakePoint(NSMaxX(area), y)];
        NSString *value = [NSString stringWithFormat:@"%.6g", low + (high-low) * i / 2];
        [value drawAtPoint:NSMakePoint(0, y-7) withAttributes:axis];
    }
    [(byStep ? @"Step 1" : @"0 ms") drawAtPoint:NSMakePoint(NSMinX(area), 0) withAttributes:axis];
    NSString *end = byStep ? [NSString stringWithFormat:@"Step %.0f", duration + 1] :
                              [NSString stringWithFormat:@"%.0f ms", duration];
    [end drawAtPoint:NSMakePoint(NSMaxX(area)-[end sizeWithAttributes:axis].width, 0) withAttributes:axis];
    double scale = NSWidth(area) / MAX(1, duration);
    NSBezierPath *line = [NSBezierPath bezierPath];
    line.lineWidth = 1.75;
    [NSColor.controlAccentColor set];
    for (NSArray *point in points) {
        NSPoint pt = NSMakePoint(NSMinX(area) + scale * [point[0] doubleValue],
                                 NSMinY(area) + NSHeight(area) * ([point[1] doubleValue]-low)/(high-low));
        if (line.empty) [line moveToPoint:pt]; else [line lineToPoint:pt];
        if (points.count <= 50) [[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(pt.x-2.5, pt.y-2.5, 5, 5)] fill];
    }
    [line stroke];
    double position = byStep ? self.stepIndex : self.elapsed;
    if (position >= 0 && position <= duration) {
        CGFloat x = NSMinX(area) + scale * position;
        [NSColor.labelColor setStroke];
        [NSBezierPath strokeLineFromPoint:NSMakePoint(x, NSMinY(area)-3) toPoint:NSMakePoint(x, NSMaxY(area)+3)];
    }
}
@end

// The sheet owns one Go recording. No adapters or saved sessions are opened here.
@interface RecordingSheet : NSObject <NSTableViewDataSource, NSTableViewDelegate>
@property uintptr_t handle;
@property NSWindow *window;
@property NSPopUpButton *captures, *flags;
@property NSButton *back, *play, *next;
@property NSButton *snapshot;
@property NSInteger snapshotNumber;
@property NSTextField *position;
@property NSSlider *slider;
@property NSTableView *table;
@property NSArray<NSDictionary *> *rows;
@property NSTimer *timer;
@property NSInteger delay;
@property BOOL report;
@property (copy) NSString *reportLayout;
@property RecordingPlot *plot;
@property BOOL updating;
@end

@implementation RecordingSheet
- (void)show:(NSArray<NSString *> *)titles file:(NSString *)file parent:(NSWindow *)parent {
    self.window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 810, 504)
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
    self.snapshot = [NSButton buttonWithTitle:@"Export Snapshot…" target:self action:@selector(exportSnapshot:)];
    self.snapshot.toolTip = @"Select one or more numeric rows from a single ECU to export all their packets.";
    NSStackView *choices = [NSStackView stackViewWithViews:@[self.captures, self.flags, self.snapshot]];

    self.table = [NSTableView new];
    self.table.accessibilityLabel = @"Recorded signals";
    self.table.dataSource = self;
    self.table.delegate = self;
    self.table.usesAlternatingRowBackgroundColors = YES;
    self.table.style = NSTableViewStylePlain;
    self.table.intercellSpacing = NSMakeSize(5, 2);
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
    self.plot = [RecordingPlot new];
    self.plot.toolTip = @"Select a signal above. Click or drag on its graph to seek.";
    [self.plot.heightAnchor constraintEqualToConstant:136].active = YES;
    __weak RecordingSheet *weakSelf = self;
    self.plot.seek = ^(int position) {
        RecordingSheet *viewer = weakSelf;
        if (!viewer.handle || viewer.report) return;
        [viewer pause];
        BOOL byStep = [viewer.plot.trace[@"StepCount"] integerValue] > 0;
        [viewer displayIndex:byStep ? position : macstream_recording_seek(viewer.handle, position) flag:-1];
    };
    NSStackView *stack = [NSStackView stackViewWithViews:@[title, choices, scroll, self.plot, self.position, controls]];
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

- (void)configureTable:(BOOL)report layout:(NSString *)layout {
    if (self.table.numberOfColumns && self.report == report && [self.reportLayout isEqual:layout]) return;
    self.reportLayout = layout;
    self.rows = @[];
    [self.table reloadData];
    for (NSTableColumn *column in self.table.tableColumns.copy) [self.table removeTableColumn:column];
    self.report = report;
    self.plot.hidden = report;
    self.snapshot.hidden = report;
    self.table.allowsMultipleSelection = !report;
    self.table.accessibilityLabel = report ? @"Saved diagnostic report" : @"Recorded signals";
    self.flags.hidden = self.slider.hidden = self.back.hidden = self.next.hidden = self.play.hidden = report;
    NSArray *specs = report ?
        @[@[@"ECU", @"ECU", @52], @[@"Source", @"Source", @116], @[@"Code", @"Code", @68],
          @[@"Label", @"Description", @182], @[@"Detail", @"Detail", @136], @[@"Value", @"Value", @86]] :
        @[@[@"ECU", @"ECU", @65], @[@"Item", @"Item", @50],
          @[@"Label", @"Recorded signal", @154], @[@"Display", @"Display", @90], @[@"Unit", @"Unit", @48],
          @[@"Packet", @"Packet", @54], @[@"Tick", @"Tick (ms)", @80], @[@"Raw", @"Raw", @72], @[@"Source", @"Bytes", @66]];
    if ([layout isEqual:@"attachments"]) {
        specs = @[@[@"Source", @"Attachment", @122], @[@"Label", @"Recorded filename", @314],
                  @[@"Detail", @"File offset", @124], @[@"Value", @"Bytes", @122]];
    } else if ([layout isEqual:@"errorText"]) {
        specs = @[@[@"Source", @"Field", @130], @[@"Label", @"Stored text", @568]];
    } else if ([layout isEqual:@"monitor"]) {
        specs = @[@[@"Source", @"Source", @120], @[@"Label", @"Saved field", @194],
                  @[@"Detail", @"Detail", @228], @[@"Value", @"Stored value", @138]];
    } else if ([layout isEqual:@"behavior"]) {
        specs = @[@[@"Source", @"Source", @116], @[@"Code", @"Code", @78],
                  @[@"Label", @"Saved field", @192], @[@"Detail", @"Detail", @184],
                  @[@"Value", @"Raw", @104]];
    } else if ([layout isEqual:@"enhanced5"]) {
        specs = @[@[@"Code", @"DTC", @90], @[@"Label", @"Description", @168], @[@"Detail", @"Detail", @152],
                  @[@"Status1", @"Confirmed", @88], @[@"Status2", @"Pending", @74],
                  @[@"Status3", @"Test failed", @88], @[@"Value", @"Count", @48]];
    } else if ([layout isEqual:@"enhanced4"]) {
        specs = @[@[@"Code", @"DTC", @90], @[@"Label", @"Description", @222], @[@"Detail", @"Memo", @168],
                  @[@"Status1", @"Current", @96], @[@"Status2", @"History", @96]];
    } else if ([layout isEqual:@"generic4"]) {
        specs = @[@[@"Code", @"DTC", @90], @[@"Label", @"Description", @186], @[@"Detail", @"Memo", @144],
                  @[@"Status1", @"Current", @86], @[@"Status2", @"Pending", @86], @[@"Status3", @"Permanent", @98]];
    } else if ([layout isEqual:@"freeze"]) {
        specs = @[@[@"Code", @"DTC", @84], @[@"Label", @"Field", @176], @[@"Source", @"Sample", @74],
                  @[@"Detail", @"Stored text", @184], @[@"Value", @"Raw", @94], @[@"Unit", @"Unit", @78]];
    } else if ([layout isEqual:@"faultDetails"]) {
        specs = @[@[@"Source", @"Source", @130], @[@"Code", @"DTC", @90], @[@"Label", @"Saved label", @168],
                  @[@"Detail", @"Detail", @170], @[@"Value", @"Raw", @126]];
    } else if ([layout isEqual:@"communication"]) {
        specs = @[@[@"Source", @"Reporting system", @190], @[@"Code", @"DTC", @94],
                  @[@"Label", @"Description", @430]];
    } else if ([layout isEqual:@"bus"]) {
        specs = @[@[@"Source", @"List", @98], @[@"Label", @"Saved label", @238],
                  @[@"Detail", @"Detail", @208], @[@"Value", @"Raw numbers", @146]];
    } else if ([layout isEqual:@"operation"]) {
        specs = @[@[@"Source", @"Source", @94], @[@"Label", @"Saved label", @158],
                  @[@"Detail", @"Detail", @158], @[@"Code", @"Note", @138],
                  @[@"Value", @"Raw numbers", @134]];
    }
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
    if ([key isEqual:@"Item"]) return [row[key] stringValue];
    if (row[key]) return row[key];
    NSDictionary *sample = row[@"Sample"];
    if (![sample isKindOfClass:NSDictionary.class]) return @"—";
    if ([key isEqual:@"Display"]) {
        id text = sample[@"display_text"];
        if ([text isKindOfClass:NSString.class]) return text;
        return sample[@"snapshot_value"] ?: @"—";
    }
    if ([key isEqual:@"Packet"]) return sample[@"packet_index"];
    if ([key isEqual:@"Tick"]) return [sample[@"tick"] stringValue];
    if ([key isEqual:@"Source"]) return sample[@"source_bytes"];
    return sample[@"status"] ?: [sample[@"raw"] stringValue];
}

- (void)updateTrace {
    NSInteger index = self.table.selectedRow;
    self.snapshot.enabled = !self.report && index >= 0 && index < self.rows.count;
    self.plot.trace = nil;
    if (!self.report && index >= 0 && index < self.rows.count) {
        NSDictionary *row = self.rows[index];
        self.plot.trace = RecordingPage(macstream_recording_trace(self.handle, [row[@"System"] intValue], [row[@"Ordinal"] intValue]));
        self.plot.caption = [NSString stringWithFormat:@"ECU %04d    ·    Row %d    ·    %@", [row[@"ECU"] intValue],
                             [row[@"Ordinal"] intValue] + 1, row[@"Label"]];
    }
    self.plot.needsDisplay = YES;
}

- (void)tableViewSelectionDidChange:(NSNotification *)notification {
    if (!self.updating && !self.report) [self updateTrace];
}

- (void)exportSnapshot:(id)sender {
    [self pause];
    if (self.report || !self.table.numberOfSelectedRows) return;
    NSArray *rows = [self.rows objectsAtIndexes:self.table.selectedRowIndexes];
    NSArray *systems = [rows valueForKey:@"System"];
    char *problem = NULL, *data = NULL;
    if ([NSSet setWithArray:systems].count == 1) {
        NSData *json = [NSJSONSerialization dataWithJSONObject:[rows valueForKey:@"Ordinal"] options:0 error:NULL];
        NSString *selection = [[NSString alloc] initWithData:json encoding:NSUTF8StringEncoding];
        data = macstream_recording_snapshot(self.handle, [systems.firstObject intValue], (char *)selection.UTF8String, &problem);
    }
    if (!data) {
        NSAlert *alert = [NSAlert new];
        alert.messageText = @"Couldn’t export this selection";
        alert.informativeText = problem ? [NSString stringWithUTF8String:problem] : @"Choose rows from a single ECU. Each ECU has its own packet clock.";
        free(problem);
        [alert beginSheetModalForWindow:self.window completionHandler:nil];
        return;
    }
    NSData *text = [NSData dataWithBytesNoCopy:data length:strlen(data) freeWhenDone:YES];
    NSSavePanel *panel = [NSSavePanel savePanel];
    panel.allowedContentTypes = @[UTTypePlainText];
    panel.message = @"Save the selected signals as tab-delimited text, one row per packet.";
    panel.nameFieldStringValue = [NSString stringWithFormat:@"Snapshot %ld ECU %04d.txt",
        (long)self.snapshotNumber, [rows.firstObject[@"ECU"] intValue]];
    [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response) {
        if (response != NSModalResponseOK) return;
        NSError *error = nil;
        if (![text writeToURL:panel.URL options:NSDataWritingAtomic error:&error]) {
            [[NSAlert alertWithError:error] beginSheetModalForWindow:self.window completionHandler:nil];
        }
    }];
}

- (void)displayIndex:(NSInteger)index flag:(NSInteger)flag {
    NSDictionary *page = RecordingPage(macstream_recording_page(self.handle, (int)self.captures.indexOfSelectedItem, (int)index, (int)flag));
    NSInteger count = [page[@"Count"] integerValue], selected = [page[@"Index"] integerValue];
    self.updating = YES;
    NSIndexSet *previous = self.table.selectedRowIndexes;
    [self configureTable:page[@"Summary"] != nil layout:page[@"Layout"] ?: @""];
    id rows = self.report ? page[@"Report"] : page[@"Rows"];
    self.rows = [rows isKindOfClass:NSArray.class] ? rows : @[];
    [self.table reloadData];
    if (!self.report && self.rows.count) {
        NSIndexSet *selection = index < 0 ? [NSIndexSet indexSetWithIndex:0] : previous;
        if (selection.count && selection.lastIndex < self.rows.count && ![self.table.selectedRowIndexes isEqual:selection]) {
            [self.table selectRowIndexes:selection byExtendingSelection:NO];
        }
    }
    self.updating = NO;
    self.plot.elapsed = [page[@"ElapsedMS"] doubleValue];
    self.plot.stepIndex = selected;
    self.snapshotNumber = [page[@"SnapshotNumber"] integerValue];
    if (index < 0) [self updateTrace];
    self.plot.needsDisplay = YES;
    if (self.report) {
        NSArray *filters = page[@"Filters"];
        self.flags.hidden = filters.count == 0;
        if (index < 0) {
            [self.flags removeAllItems];
            self.flags.accessibilityLabel = @"Report filter";
            self.flags.enabled = filters.count > 1;
            if (filters.count) {
                [self.flags addItemsWithTitles:filters];
                [self.flags selectItemAtIndex:0];
            }
        }
        self.position.stringValue = page[@"Summary"];
        return;
    }
    self.flags.accessibilityLabel = @"Recording flags";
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
    if (!self.report && self.flags.indexOfSelectedItem < 1) return;
    [self pause];
    [self displayIndex:0 flag:self.flags.indexOfSelectedItem - 1];
    if (self.report) [self.table scrollPoint:NSZeroPoint];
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
    panel.message = @"Review a saved Techstream recording or diagnostic report offline.";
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
