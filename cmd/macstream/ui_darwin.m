#import <AppKit/AppKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#include <string.h>
#import "_cgo_export.h"
#import "ui.h"

static NSTextField *Label(NSString *text, CGFloat size, NSFontWeight weight, NSColor *color) {
    NSTextField *label = [NSTextField labelWithString:text];
    label.font = [NSFont systemFontOfSize:size weight:weight];
    label.textColor = color;
    return label;
}

static NSTextField *Note(NSString *text) {
    NSTextField *label = [NSTextField wrappingLabelWithString:text];
    label.font = [NSFont systemFontOfSize:13];
    label.textColor = NSColor.secondaryLabelColor;
    // Below NSLayoutPriorityWindowSizeStayPut so long notes wrap instead of widening the window.
    [label setContentCompressionResistancePriority:NSLayoutPriorityWindowSizeStayPut - 1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    return label;
}

static NSStackView *Stack(NSUserInterfaceLayoutOrientation direction, CGFloat gap, NSArray<NSView *> *items) {
    NSStackView *stack = [NSStackView stackViewWithViews:items];
    stack.orientation = direction;
    stack.spacing = gap;
    stack.alignment = direction == NSUserInterfaceLayoutOrientationVertical ? NSLayoutAttributeLeading : NSLayoutAttributeCenterY;
    return stack;
}

static NSView *Spacer(void) {
    NSView *spacer = [NSView new];
    [spacer setContentHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    return spacer;
}

static void Fill(NSView *parent, NSView *child, CGFloat vertical, CGFloat horizontal) {
    child.translatesAutoresizingMaskIntoConstraints = NO;
    [parent addSubview:child];
    [NSLayoutConstraint activateConstraints:@[
        [child.leadingAnchor constraintEqualToAnchor:parent.leadingAnchor constant:horizontal],
        [child.trailingAnchor constraintEqualToAnchor:parent.trailingAnchor constant:-horizontal],
        [child.topAnchor constraintEqualToAnchor:parent.topAnchor constant:vertical],
        [child.bottomAnchor constraintEqualToAnchor:parent.bottomAnchor constant:-vertical],
    ]];
}

static NSView *Card(NSView *child) {
    NSBox *box = [NSBox new];
    box.boxType = NSBoxCustom;
    box.borderColor = NSColor.separatorColor;
    box.borderWidth = 1;
    box.cornerRadius = 8;
    box.fillColor = NSColor.controlBackgroundColor;
    Fill(box.contentView, child, 13, 16);
    return box;
}

static void FullWidth(NSStackView *parent, NSView *child) {
    [parent addArrangedSubview:child];
    [child.widthAnchor constraintEqualToAnchor:parent.widthAnchor].active = YES;
}

static NSArray *Items(id value) {
    return [value isKindOfClass:NSArray.class] ? value : @[];
}

static NSDictionary *Fields(id value) {
    return [value isKindOfClass:NSDictionary.class] ? value : @{};
}

static NSString *String(id value) {
    return [value isKindOfClass:NSString.class] ? value : @"";
}

static NSView *Chip(NSString *value) {
    NSColor *color = NSColor.secondaryLabelColor;
    if ([@[@"PASS", @"OK", @"READ OK", @"CLOSED", @"LOCKED", @"VERIFIED", @"CONNECTED", @"COMPLETE", @"CLEARED", @"LAMP OFF"] containsObject:value]) color = NSColor.systemGreenColor;
    if ([@[@"OPEN", @"UNLOCKED", @"PROBE", @"READ PROBE", @"PARTIAL", @"SEGMENTED", @"ERROR", @"INCOMPLETE", @"NOT CLEARED", @"LAMP ON"] containsObject:value] ||
        [value hasPrefix:@"NRC "] || [value hasSuffix:@" CODE"] || [value hasSuffix:@" CODES"]) color = NSColor.systemOrangeColor;
    if ([@[@"ON", @"DEMO"] containsObject:value]) color = NSColor.controlAccentColor;
    if ([value isEqualToString:@"FAIL"]) color = NSColor.systemRedColor;
    NSTextField *text = Label(value, 11, NSFontWeightSemibold, color);
    text.font = [NSFont monospacedSystemFontOfSize:11 weight:NSFontWeightSemibold];
    text.alignment = NSTextAlignmentCenter;
    NSBox *box = [NSBox new];
    box.boxType = NSBoxCustom;
    box.cornerRadius = 5;
    // A tinted fill alone is faint with Increase Contrast on, so outline the chip in its own color.
    // shortcut: read when the chip is built, so a change shows on the next refresh of that page.
    box.borderWidth = NSWorkspace.sharedWorkspace.accessibilityDisplayShouldIncreaseContrast ? 1 : 0;
    box.borderColor = color;
    box.contentViewMargins = NSZeroSize; // NSBox adds 5 pt on every side by default, which made chips taller than a table row.
    box.fillColor = [color colorWithAlphaComponent:0.12];
    Fill(box.contentView, text, 3, 7);
    return box;
}

// A fixed-width column cell so chips line up from row to row. Empty status leaves the column blank.
static NSView *ChipCell(NSString *status, CGFloat width) {
    NSView *cell = [NSView new];
    [cell.widthAnchor constraintEqualToConstant:width].active = YES;
    if (status.length) Fill(cell, Chip(status), 0, 0);
    return cell;
}

// Only confirmed and in-progress readings get a chip; the rest answered but have no confirmed meaning yet.
static NSView *EvidenceCell(NSString *evidence) {
    BOOL shown = [evidence isEqualToString:@"VERIFIED"] || [evidence isEqualToString:@"PROBE"];
    return ChipCell(shown ? evidence : @"", 82);
}

static void Highlight(NSView *view, BOOL on) {
    view.wantsLayer = YES;
    view.layer.cornerRadius = 5;
    view.layer.backgroundColor = on ? [NSColor.controlAccentColor colorWithAlphaComponent:0.22].CGColor : nil;
}

static NSView *HeaderCell(NSString *title, CGFloat width) {
    NSTextField *label = Label(title, 11, NSFontWeightSemibold, NSColor.secondaryLabelColor);
    label.alignment = NSTextAlignmentCenter;
    NSView *cell = [NSView new];
    [cell.widthAnchor constraintEqualToConstant:width].active = YES;
    Fill(cell, label, 0, 0);
    return cell;
}

static NSString *BodyValue(NSString *reading) {
    if ([reading isEqualToString:@"Fully closed"]) return @"CLOSED";
    if ([reading isEqualToString:@"Selected"]) return @"ON";
    if ([reading isEqualToString:@"Not selected"]) return @"OFF";
    if ([reading hasPrefix:@"Raw "]) return [@"RAW " stringByAppendingString:[reading substringFromIndex:4]];
    return reading.uppercaseString;
}

static void ClearRows(NSStackView *stack) {
    for (NSView *row in stack.arrangedSubviews) [row removeFromSuperview];
}

static void ShowChip(NSStackView *stack, NSString *status) {
    if ([[stack.arrangedSubviews.firstObject identifier] isEqualToString:status]) return;
    ClearRows(stack);
    if (!status.length) return;
    NSView *chip = Chip(status);
    chip.identifier = status;
    [stack addArrangedSubview:chip];
}

static NSString *ReadStatus(NSArray *rows) {
    if (!rows.count) return @"";
    NSUInteger unavailable = 0;
    for (NSDictionary *row in rows) {
        if ([row[@"Reading"] isEqualToString:@"Unavailable"]) unavailable++;
    }
    if (unavailable == rows.count) return @"FAIL";
    return unavailable ? @"PARTIAL" : @"OK";
}

static void ReplaceBodyRows(NSStackView *stack, NSArray *rows, NSString *hint) {
    ClearRows(stack);
    if (rows.count == 0) FullWidth(stack, Note(hint));
    for (NSDictionary *row in rows) {
        FullWidth(stack, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
            Label(String(row[@"Name"]), 13, NSFontWeightRegular, NSColor.labelColor), Spacer(),
            Chip(BodyValue(String(row[@"Reading"])))
        ]));
    }
}

static NSView *AtTop(NSView *content) {
    NSView *view = [NSView new];
    content.translatesAutoresizingMaskIntoConstraints = NO;
    [view addSubview:content];
    [NSLayoutConstraint activateConstraints:@[
        [content.leadingAnchor constraintEqualToAnchor:view.leadingAnchor],
        [content.trailingAnchor constraintEqualToAnchor:view.trailingAnchor],
        [content.topAnchor constraintEqualToAnchor:view.topAnchor]
    ]];
    return view;
}

static NSArray *JSONItems(char *json) {
    NSData *data = [NSData dataWithBytes:json length:strlen(json)];
    free(json);
    return Items([NSJSONSerialization JSONObjectWithData:data options:0 error:NULL]);
}

// Every word of the query must appear somewhere in the text, so "driver lock" finds "Driver door lock position".
static BOOL Matches(NSString *text, NSString *query) {
    for (NSString *word in [query componentsSeparatedByCharactersInSet:NSCharacterSet.whitespaceCharacterSet]) {
        if (word.length && ![text localizedCaseInsensitiveContainsString:word]) return NO;
    }
    return YES;
}

static NSDictionary *CatalogPage(NSString *query, NSString *kind, NSString *scope, int profile, int category, int offset) {
    char *json = macstream_catalog_search((char *)query.UTF8String, (char *)kind.UTF8String, (char *)scope.UTF8String,
                                         profile, category, offset);
    NSData *data = [NSData dataWithBytesNoCopy:json length:strlen(json) freeWhenDone:YES];
    return Fields([NSJSONSerialization JSONObjectWithData:data options:0 error:NULL]);
}

static NSString *RecordKey(NSString *module, NSString *identifier) {
    return [NSString stringWithFormat:@"%@|%@", module, identifier];
}

static NSString *Trimmed(NSString *text) {
    return [text stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
}

// "Dec 5, 2026 at 2:00:10 PM" for an RFC 3339 time from Go, or the text unchanged if it doesn't parse.
static NSString *DisplayTime(NSString *text) {
    NSDate *date = [[NSISO8601DateFormatter new] dateFromString:text];
    return date ? [NSDateFormatter localizedStringFromDate:date dateStyle:NSDateFormatterMediumStyle timeStyle:NSDateFormatterMediumStyle] : text;
}

static NSTextField *CardTitle(NSString *text) {
    return Label(text, 13, NSFontWeightSemibold, NSColor.labelColor);
}

static NSStackView *Stat(NSTextField *value, NSString *caption) {
    value.font = [NSFont monospacedDigitSystemFontOfSize:22 weight:NSFontWeightSemibold];
    return Stack(NSUserInterfaceLayoutOrientationVertical, 1, @[value, Label(caption, 10, NSFontWeightSemibold, NSColor.secondaryLabelColor)]);
}

static NSString *ProfileTitle(NSString *profile) {
    if ([profile isEqualToString:@"tundra"]) return @"2023 Toyota Tundra";
    if ([profile isEqualToString:@"other"]) return @"Toyota · Legacy UDS";
    return @"Toyota · Standard OBD-II";
}

// Sidebar, Go menu, Quick Access and search navigate by row. Tundra pages only append rows.
static NSArray<NSDictionary *> *Pages(BOOL tundra) {
    NSArray *common = @[
        @{@"title": @"Home", @"symbol": @"house", @"tab": @0,
          @"summary": @"Connect an adapter, read the VIN and run a health check.", @"keywords": @"connect adapter interface WiCAN J2534 OpenPort Mini-VCI Veepeak BLE VIN"},
        @{@"group": @"Diagnostics"},
        @{@"title": @"Trouble Codes", @"symbol": @"exclamationmark.triangle", @"tab": @1,
          @"summary": @"Read trouble codes for the selected vehicle profile.", @"keywords": @"DTC health check scan modules report"},
        @{@"title": @"Live Data", @"symbol": @"waveform.path.ecg", @"tab": @2,
          @"summary": @"Graph live powertrain readings advertised by the ECU.", @"keywords": @"PID graph RPM speed coolant fuel voltage OBD"},
        @{@"title": @"Saved Data", @"symbol": @"clock.arrow.circlepath", @"tab": @5,
          @"summary": @"Browse saved diagnostic sessions. Compare two or export one.", @"keywords": @"history sessions saved compare export PDF CSV share report"},
        @{@"title": @"Utilities", @"symbol": @"wrench.and.screwdriver", @"tab": @6,
          @"summary": @"Readiness monitors, emissions tests, calibration IDs, supply voltage and a passive CAN bus check.",
          @"keywords": [@"readiness monitors emissions MIL check engine mode 06 test results limits pass fail calibration CVN software voltage battery CAN bus frames rate listen"
                         stringByAppendingString:tundra ? @" identifier discovery DID scan sweep find unlisted" : @""]},
    ];
    if (!tundra) return common;
    return [common arrayByAddingObjectsFromArray:@[
        @{@"group": @"2023 Tundra"},
        @{@"title": @"Data List", @"symbol": @"list.bullet.rectangle", @"tab": @3, @"section": @0,
          @"summary": @"Main Body snapshot: locks, rear glass and switch inputs.", @"keywords": @"door lock openings hood tailgate main body mirror cargo light illumination"},
        @{@"title": @"Active Tests", @"symbol": @"bolt.horizontal.circle", @"tab": @3, @"section": @1,
          @"summary": @"Run actuator tests such as the interior lamps and front blower.", @"keywords": @"lamp blower actuator control"},
        @{@"title": @"Customize", @"symbol": @"slider.horizontal.3", @"tab": @3, @"section": @2,
          @"summary": @"Read and change vehicle options, such as window closing from the metal key.", @"keywords": @"settings options preferences window key"},
        @{@"title": @"Signal Map", @"symbol": @"point.3.connected.trianglepath.dotted", @"tab": @3, @"section": @5,
          @"summary": @"Read every Data List record that answered on this truck and compare reads.", @"keywords": @"DID records read all compare changes 0x22"},
        @{@"title": @"ECU Evidence", @"symbol": @"checkmark.seal", @"tab": @3, @"section": @4,
          @"summary": @"Read-only Main Body comparisons with a copyable report.", @"keywords": @"evidence compare report verify"},
        @{@"title": @"Catalog", @"symbol": @"books.vertical", @"tab": @3, @"section": @3,
          @"summary": @"Browse fields, Customize groups, Active Tests and investigation highlights.", @"keywords": @"operations systems priorities catalog"},
        @{@"title": @"Modules", @"symbol": @"cpu", @"tab": @3, @"section": @6,
          @"summary": @"Techstream's ECU menu for each 2023 Tundra profile, with every Data List and its readings.", @"keywords": @"ECU module picker Techstream All Data groups Diagnosis readings field profile HEV"},
    ]];
}

// A borderless button that opens another page; destination holds row and optional select or filter.
@interface LinkButton : NSButton
@property NSDictionary *destination;
@end

@implementation LinkButton
@end

@interface ScrollDocument : NSView
@end

@implementation ScrollDocument
- (BOOL)isFlipped { return YES; }
@end

// Puts content at the top of a scroll view. Lay out the scroll view first so its width is known.
static void SetDocument(NSScrollView *scroll, NSView *content) {
    CGFloat width = scroll.contentSize.width;
    NSView *document = [[ScrollDocument alloc] initWithFrame:NSMakeRect(0, 0, width, 1)];
    document.autoresizingMask = NSViewWidthSizable;
    content.translatesAutoresizingMaskIntoConstraints = NO;
    [document addSubview:content];
    [NSLayoutConstraint activateConstraints:@[
        [content.topAnchor constraintEqualToAnchor:document.topAnchor],
        [content.leadingAnchor constraintEqualToAnchor:document.leadingAnchor],
        [content.trailingAnchor constraintEqualToAnchor:document.trailingAnchor]
    ]];
    scroll.documentView = document;
    [document layoutSubtreeIfNeeded];
    [document setFrameSize:NSMakeSize(width, ceil(NSHeight(content.frame)))];
}

static NSScrollView *Scroller(void) {
    NSScrollView *scroll = [NSScrollView new];
    scroll.hasVerticalScroller = YES;
    scroll.drawsBackground = NO;
    [scroll setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationVertical];
    return scroll;
}

static NSArray<NSColor *> *SeriesColors(void) {
    return @[NSColor.systemBlueColor, NSColor.systemOrangeColor, NSColor.systemGreenColor, NSColor.systemPinkColor];
}

// Minimum, maximum and average of a series, or nil when it has no samples.
static NSArray<NSNumber *> *SeriesStats(NSArray<NSNumber *> *values) {
    if (!values.count) return nil;
    double low = values[0].doubleValue, high = low, sum = 0;
    for (NSNumber *value in values) {
        low = MIN(low, value.doubleValue);
        high = MAX(high, value.doubleValue);
        sum += value.doubleValue;
    }
    return @[@(low), @(high), @(sum / values.count)];
}

static NSString *Reading(double value) { return [NSString stringWithFormat:@"%.1f", value]; }

static NSView *ValueCell(NSString *text, CGFloat width, BOOL header) {
    NSTextField *label = header ? Label(text, 11, NSFontWeightSemibold, NSColor.secondaryLabelColor) : Label(text, 13, NSFontWeightRegular, NSColor.labelColor);
    if (!header) label.font = [NSFont monospacedDigitSystemFontOfSize:13 weight:NSFontWeightRegular];
    label.alignment = NSTextAlignmentRight;
    NSView *cell = [NSView new];
    [cell.widthAnchor constraintEqualToConstant:width].active = YES;
    Fill(cell, label, 0, 0);
    return cell;
}

// Readings arrive metric. Settings can show speed in mph and temperature in °F; the graph, table and recordings all use this.
static NSDictionary *DisplaySignal(NSDictionary *signal) {
    NSUserDefaults *settings = NSUserDefaults.standardUserDefaults;
    NSString *unit = String(signal[@"Unit"]);
    double scale, offset = 0;
    if ([unit isEqualToString:@"km/h"] && [[settings stringForKey:@"SpeedUnit"] isEqualToString:@"mph"]) {
        unit = @"mph";
        scale = 1 / 1.609344;
    } else if ([unit isEqualToString:@"°C"] && [[settings stringForKey:@"TemperatureUnit"] isEqualToString:@"°F"]) {
        unit = @"°F";
        scale = 1.8;
        offset = 32;
    } else {
        return signal;
    }
    NSMutableArray *history = [NSMutableArray new];
    for (NSNumber *value in Items(signal[@"History"])) [history addObject:@(value.doubleValue * scale + offset)];
    NSMutableDictionary *shown = [signal mutableCopy];
    shown[@"Unit"] = unit;
    shown[@"History"] = history;
    if (history.count) shown[@"Reading"] = Reading([history.lastObject doubleValue]);
    return shown;
}

static NSArray *DisplaySignals(NSArray *signals) {
    NSMutableArray *shown = [NSMutableArray new];
    for (id signal in signals) [shown addObject:DisplaySignal(Fields(signal))];
    return shown;
}

// Overlay graph of up to four series on one time axis. Each series is scaled to its own range;
// the legend beside it carries the units and values.
@interface Plot : NSView
@property NSArray<NSArray<NSNumber *> *> *series;
@property NSArray<NSNumber *> *ages; // seconds before the newest sample, oldest first, right-aligned like the series
@end

@implementation Plot
- (void)drawRect:(NSRect)dirtyRect {
    [super drawRect:dirtyRect];
    const NSUInteger capacity = 60;
    NSRect plot = NSMakeRect(8, 22, NSWidth(self.bounds) - 16, NSHeight(self.bounds) - 30);
    CGFloat dx = NSWidth(plot) / (capacity - 1);
    [NSColor.separatorColor setStroke];
    for (NSUInteger i = 0; i <= 4; i++) {
        CGFloat y = NSMinY(plot) + NSHeight(plot) * i / 4;
        [NSBezierPath strokeLineFromPoint:NSMakePoint(NSMinX(plot), y) toPoint:NSMakePoint(NSMaxX(plot), y)];
    }
    NSDictionary *axis = @{NSFontAttributeName: [NSFont monospacedDigitSystemFontOfSize:10 weight:NSFontWeightRegular],
                           NSForegroundColorAttributeName: NSColor.secondaryLabelColor};
    // A gridline every ten samples from the newest, labelled with the time actually recorded for that sample.
    for (NSUInteger back = 0; back < capacity; back += 10) {
        CGFloat x = NSMaxX(plot) - dx * back;
        [NSColor.separatorColor setStroke]; // drawing the previous label changed the context's colour
        [NSBezierPath strokeLineFromPoint:NSMakePoint(x, NSMinY(plot)) toPoint:NSMakePoint(x, NSMaxY(plot))];
        if (back >= self.ages.count) continue;
        double age = self.ages[self.ages.count - 1 - back].doubleValue;
        NSString *text = back == 0 ? @"now" : [NSString stringWithFormat:@"−%.0f s", age];
        NSSize size = [text sizeWithAttributes:axis];
        [text drawAtPoint:NSMakePoint(MAX(NSMinX(plot), x - size.width / (back == 0 ? 1 : 2)), 4) withAttributes:axis];
    }
    [self.series enumerateObjectsUsingBlock:^(NSArray<NSNumber *> *values, NSUInteger index, BOOL *stop) {
        NSArray<NSNumber *> *stats = SeriesStats(values);
        if (!stats) return;
        double low = stats[0].doubleValue, high = stats[1].doubleValue;
        NSColor *color = SeriesColors()[index % SeriesColors().count];
        NSBezierPath *line = [NSBezierPath bezierPath];
        line.lineWidth = 1.75;
        line.lineJoinStyle = NSLineJoinStyleRound;
        for (NSUInteger i = 0; i < values.count; i++) {
            double ratio = high == low ? 0.5 : (values[i].doubleValue - low) / (high - low);
            NSPoint point = NSMakePoint(NSMaxX(plot) - dx * (values.count - i - 1), NSMinY(plot) + ratio * NSHeight(plot));
            if (i == 0) [line moveToPoint:point];
            else [line lineToPoint:point];
        }
        [color set];
        if (values.count == 1) [[NSBezierPath bezierPathWithOvalInRect:NSInsetRect(NSMakeRect(line.currentPoint.x, line.currentPoint.y, 0, 0), -2.5, -2.5)] fill];
        else [line stroke];
    }];
}
@end

@interface Dashboard : NSObject <NSApplicationDelegate, NSSearchFieldDelegate, NSTableViewDataSource, NSTableViewDelegate, NSToolbarDelegate>
@property NSWindow *window;
@property NSDictionary *state;
@property NSArray<NSDictionary *> *pages;
@property NSInteger tab;
@property NSInteger tundraSection;
@property NSDictionary<NSNumber *, NSDictionary *> *modulesByCategory;
@property NSArray<NSDictionary *> *moduleProfiles, *moduleRows, *readingRows;
@property NSNumber *moduleCategory;
@property NSPopUpButton *moduleProfile, *moduleGroup;
@property NSTableView *moduleTable, *readingTable;
@property NSSearchField *readingFilter;
@property NSTextField *moduleInfo, *readingCount, *moduleReadHint;
@property NSButton *moduleReadButton;
@property NSButton *moduleChangeButton;
@property NSString *renderedModuleRead;
@property NSInteger pageRow;
@property NSInteger returnRow;
@property NSTableView *sidebar;
@property NSSearchToolbarItem *searchItem;
@property NSArray<NSDictionary *> *signalEntries;
@property NSDictionary<NSString *, NSDictionary *> *signalsByKey; // "Module|0x1234", since IDs repeat across modules
@property NSDictionary<NSString *, NSString *> *catalogTitles;   // same key, using the catalog's system
@property NSString *selectedRecord;
@property NSMutableDictionary<NSString *, NSView *> *signalRowViews;
@property NSStackView *recordInspector;
@property NSView *inspectorCard;
@property NSMutableDictionary<NSString *, NSMutableArray *> *signalHistory;
@property NSString *historyTime;
@property NSInteger searchSelection;
@property NSDictionary<NSString *, NSNumber *> *settingIndexes;
@property NSStackView *ecuList;
@property NSArray *renderedModules;
@property LinkButton *settingCatalogLink;
@property NSMutableArray<NSDictionary *> *searchResults;
@property NSMutableArray<NSView *> *searchRows;
@property NSSearchField *signalMapFilter;
@property NSTextField *tundraTitle;
@property NSProgressIndicator *busyIndicator;
@property NSTextField *statusDetail;
@property NSStackView *connectionChip;
@property NSTextField *scanInfo;
@property NSTextField *moduleCount;
@property NSTextField *faultModuleCount;
@property NSTextField *codeCount;
@property NSButton *healthScan;
@property NSTextField *status;
@property NSButton *demoButton;
@property NSView *host;
@property NSView *page;
@property NSStackView *overview;
@property NSStackView *kwpFields;
@property NSTextField *adapterInfo;
@property NSTextField *vehicleInfo;
@property NSTextField *details;
@property NSPopUpButton *driver;
@property NSTextField *path;
@property NSTextField *port;
@property NSTextField *address;
@property NSButton *choose;
@property NSButton *connect;
@property NSButton *scan;
@property NSButton *live;
@property NSTextField *liveHint;
@property NSSegmentedControl *liveMode;
@property NSPopUpButton *liveItems;
@property NSArray<NSString *> *liveItemNames;
@property NSButton *liveFreeze;
@property NSButton *liveRecord;
@property NSArray *frozenSignals; // the Signals snapshot shown while Freeze is on
@property NSArray<NSDate *> *frozenTimes;
@property NSMutableArray<NSDate *> *sampleTimes; // when each live sample arrived, newest last
@property NSInteger lastSample;
@property NSFileHandle *recordHandle;
@property NSString *recordName;
@property NSArray<NSView *> *tundraSections;
@property NSTextField *tundraSession;
@property NSSearchField *catalogSearch;
@property NSPopUpButton *catalogKind, *catalogProfile, *catalogModule;
@property NSButton *catalogPrevious, *catalogNext;
@property NSTextField *catalogCount;
@property NSScrollView *catalogScroll;
@property NSArray<NSDictionary *> *catalogEntries;
@property NSButton *bodyRead;
@property NSStackView *bodySnapshot;
@property NSStackView *bodyStatus;
@property NSButton *openingsRead;
@property NSStackView *openingsSnapshot;
@property NSStackView *openingsStatus;
@property NSArray *renderedBody;
@property NSArray *renderedOpenings;
@property NSString *snapshotHint;
@property NSArray<NSDictionary *> *settingsEntries;
@property NSTableView *settingsTable;
@property NSInteger selectedSettingRow;
@property NSMutableDictionary<NSString *, NSNumber *> *settingDrafts;
@property NSString *shownSettingKey;
@property NSTextField *settingTitle;
@property NSTextField *settingDescription;
@property NSTextField *settingReference;
@property NSTextField *settingCurrent;
@property NSTextField *settingHint;
@property NSTextField *settingChoicesText;
@property NSPopUpButton *settingChoice;
@property NSButton *settingRead;
@property NSButton *settingApply;
@property NSButton *demoLampTest;
@property NSPopUpButton *truckTest;
@property NSButton *truckTestRun;
@property NSStackView *truckTestState;
@property NSTextField *truckTestStatus;
@property NSArray *activeTests;
@property NSStackView *lampState;
@property NSTextField *demoLampResult;
@property NSSlider *demoBlower;
@property NSTextField *blowerLevel;
@property NSTextField *blowerHint;
@property NSButton *blowerRun;
@property NSButton *evidenceRead;
@property NSPopUpButton *evidenceShare;
@property NSTextField *evidenceSummary;
@property NSStackView *evidenceRows;
@property NSArray *renderedEvidence;
@property NSString *evidenceHint;
@property NSButton *signalMapRead;
@property NSPopUpButton *signalMapShare;
@property NSButton *signalMapChangedOnly;
@property NSTextField *signalMapSummary;
@property NSScrollView *signalMapScroll;
@property NSArray *renderedSignalMap;
@property NSString *signalMapHint;
@property NSPopUpButton *codesShare;
@property NSTableView *sessionsTable;
@property NSArray<NSDictionary *> *sessions;
@property NSString *sessionsKey; // the Saved map the list was loaded for
@property NSScrollView *savedDetail;
@property NSTextField *savedHint;
@property NSButton *savedChangesOnly;
@property NSPopUpButton *savedShare;
@property NSMenu *goMenu;
@property BOOL tundraShown;
@property NSArray<NSView *> *tundraShortcuts; // Quick Access rows for Tundra pages
@property NSString *previewProfile; // Offline only, never sent on connect.
@property NSString *handledVIN;
@property NSButton *selectVehicleButton;
@property NSString *decodedVIN;
@property NSDictionary *decodedInfo;
@property NSTextField *profileInfo;
@property NSWindow *settingsWindow;
@property NSPopUpButton *settingsAdapter;
@property NSTextField *logNote;
@property NSWindow *vehicleSheet;
@property NSTextField *vehicleSheetInfo;
@property NSButton *vehicleSheetRead;
@property NSButton *vehicleSheetSave;
@property NSArray<NSButton *> *vehicleChoices;
@property NSArray *vehicleSheetContext;
@property NSView *assistant;
@property NSArray<NSImageView *> *assistantIcons;
@property NSArray<NSTextField *> *assistantSteps;
@property NSButton *assistantReadVIN;
@property NSButton *clearCodes;
@property NSWindow *clearSheet;
@property NSArray<NSButton *> *clearChoices; // one per module address, identifier holds the address
@property NSButton *clearConfirm;
@property NSButton *clearApply;
@property NSScrollView *utilitiesScroll;
@property NSString *utilitiesKey; // the state the Utilities page was last built for
@property NSPopUpButton *discoveryModule; // kept across Utilities rebuilds so the choice and range survive state updates
@property NSTextField *discoveryFrom, *discoveryTo;
@property NSScrollView *scroll;
@property NSStackView *rows;
@property NSInteger previousTab;
@end

static Dashboard *dashboard;

@implementation Dashboard
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    self.state = @{ @"Status": @"Disconnected" };
    self.previousTab = -1;
    self.pageRow = -1;
    self.pages = Pages(NO);
    NSMenu *menuBar = [NSMenu new];
    NSMenuItem *appMenuItem = [NSMenuItem new];
    [menuBar addItem:appMenuItem];
    appMenuItem.submenu = [[NSMenu alloc] initWithTitle:@"MacStream"];
    [appMenuItem.submenu addItemWithTitle:@"About MacStream" action:@selector(showAbout:) keyEquivalent:@""].target = self;
    [appMenuItem.submenu addItem:NSMenuItem.separatorItem];
    [appMenuItem.submenu addItemWithTitle:@"Settings…" action:@selector(showSettings:) keyEquivalent:@","].target = self;
    [appMenuItem.submenu addItem:NSMenuItem.separatorItem];
    [appMenuItem.submenu addItemWithTitle:@"Quit MacStream" action:@selector(terminate:) keyEquivalent:@"q"];
    // File's Share items act on the session the current page shows; validateMenuItem: enables them.
    NSMenuItem *file = [NSMenuItem new];
    [menuBar addItem:file];
    file.submenu = [[NSMenu alloc] initWithTitle:@"File"];
    for (NSArray *item in @[@[@"Copy Report", @"shareCopy:"], @[@"Copy for Public Issue", @"sharePublic:"], @[@"Export as PDF…", @"sharePDF:"], @[@"Export as CSV…", @"shareCSV:"]]) {
        NSMenuItem *entry = [file.submenu addItemWithTitle:item[0] action:NSSelectorFromString(item[1]) keyEquivalent:@""];
        entry.target = self;
        entry.representedObject = @"page";
    }
    [file.submenu addItem:NSMenuItem.separatorItem];
    [file.submenu addItemWithTitle:@"Select Vehicle…" action:@selector(selectVehicle:) keyEquivalent:@""].target = self;
    [file.submenu addItemWithTitle:@"Connection Assistant" action:@selector(showAssistant:) keyEquivalent:@""].target = self;
    NSMenuItem *edit = [NSMenuItem new];
    [menuBar addItem:edit];
    edit.submenu = [[NSMenu alloc] initWithTitle:@"Edit"];
    [edit.submenu addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
    [edit.submenu addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
    [edit.submenu addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
    [edit.submenu addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
    NSMenuItem *trash = [edit.submenu addItemWithTitle:@"Move to Trash" action:@selector(trashSessions:) keyEquivalent:@"\b"];
    trash.target = self;
    [edit.submenu addItemWithTitle:@"Rename Session…" action:@selector(renameSession:) keyEquivalent:@""].target = self;
    [edit.submenu addItem:NSMenuItem.separatorItem];
    [edit.submenu addItemWithTitle:@"Find…" action:@selector(focusSearch:) keyEquivalent:@"f"];
    NSMenuItem *go = [NSMenuItem new];
    [menuBar addItem:go];
    go.submenu = [[NSMenu alloc] initWithTitle:@"Go"];
    [go.submenu addItemWithTitle:@"Search and Actions…" action:@selector(focusSearch:) keyEquivalent:@"k"];
    [go.submenu addItem:NSMenuItem.separatorItem];
    self.goMenu = go.submenu;
    [self rebuildGoMenu];
    NSApp.mainMenu = menuBar;

    self.window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1100, 720)
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable |
            NSWindowStyleMaskResizable | NSWindowStyleMaskFullSizeContentView
        backing:NSBackingStoreBuffered defer:NO];
    self.window.title = @"MacStream";
    self.window.toolbarStyle = NSWindowToolbarStyleUnified;
    self.demoButton = [NSButton buttonWithTitle:@"Try Demo" target:self action:@selector(demoOrDisconnect:)];
    NSToolbar *toolbar = [[NSToolbar alloc] initWithIdentifier:@"MacStream"];
    toolbar.delegate = self;
    toolbar.displayMode = NSToolbarDisplayModeIconOnly;
    self.window.toolbar = toolbar;

    self.sidebar = [NSTableView new];
    self.sidebar.style = NSTableViewStyleSourceList;
    self.sidebar.headerView = nil;
    self.sidebar.columnAutoresizingStyle = NSTableViewFirstColumnOnlyAutoresizingStyle;
    [self.sidebar addTableColumn:[[NSTableColumn alloc] initWithIdentifier:@"page"]];
    self.sidebar.dataSource = self;
    self.sidebar.delegate = self;
    self.sidebar.accessibilityLabel = @"Sections";
    NSScrollView *sidebarScroll = [NSScrollView new];
    sidebarScroll.documentView = self.sidebar;
    sidebarScroll.drawsBackground = NO;
    NSViewController *sidebarController = [NSViewController new];
    sidebarController.view = sidebarScroll;

    self.host = [NSView new];
    self.busyIndicator = [NSProgressIndicator new];
    self.busyIndicator.style = NSProgressIndicatorStyleSpinning;
    self.busyIndicator.controlSize = NSControlSizeSmall;
    self.busyIndicator.displayedWhenStopped = NO;
    self.status = Label(@"Disconnected", 11, NSFontWeightSemibold, NSColor.secondaryLabelColor);
    self.statusDetail = Label(@"", 11, NSFontWeightRegular, NSColor.secondaryLabelColor);
    self.statusDetail.font = [NSFont monospacedSystemFontOfSize:11 weight:NSFontWeightRegular];
    self.statusDetail.lineBreakMode = NSLineBreakByTruncatingMiddle;
    [self.statusDetail setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSStackView *statusBar = Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[self.busyIndicator, self.status, Spacer(), self.statusDetail]);
    statusBar.edgeInsets = NSEdgeInsetsMake(5, 16, 6, 16);
    NSBox *line = [NSBox new];
    line.boxType = NSBoxSeparator;
    NSView *content = [NSView new];
    for (NSView *view in @[self.host, line, statusBar]) {
        view.translatesAutoresizingMaskIntoConstraints = NO;
        [content addSubview:view];
    }
    [NSLayoutConstraint activateConstraints:@[
        [self.host.topAnchor constraintEqualToAnchor:content.safeAreaLayoutGuide.topAnchor constant:18],
        [self.host.leadingAnchor constraintEqualToAnchor:content.leadingAnchor constant:24],
        [self.host.trailingAnchor constraintEqualToAnchor:content.trailingAnchor constant:-24],
        [self.host.bottomAnchor constraintEqualToAnchor:line.topAnchor constant:-14],
        [line.leadingAnchor constraintEqualToAnchor:content.leadingAnchor],
        [line.trailingAnchor constraintEqualToAnchor:content.trailingAnchor],
        [line.bottomAnchor constraintEqualToAnchor:statusBar.topAnchor],
        [statusBar.leadingAnchor constraintEqualToAnchor:content.leadingAnchor],
        [statusBar.trailingAnchor constraintEqualToAnchor:content.trailingAnchor],
        [statusBar.bottomAnchor constraintEqualToAnchor:content.bottomAnchor],
    ]];
    NSViewController *contentController = [NSViewController new];
    contentController.view = content;

    NSSplitViewController *split = [NSSplitViewController new];
    NSSplitViewItem *sidebarItem = [NSSplitViewItem sidebarWithViewController:sidebarController];
    sidebarItem.minimumThickness = 190;
    sidebarItem.maximumThickness = 280;
    [split addSplitViewItem:sidebarItem];
    NSSplitViewItem *contentItem = [NSSplitViewItem splitViewItemWithViewController:contentController];
    contentItem.minimumThickness = 640;
    [split addSplitViewItem:contentItem];
    split.splitView.autosaveName = @"MacStreamSidebar";
    self.window.contentViewController = split;
    [self.window setContentSize:NSMakeSize(1100, 720)];
    self.window.contentMinSize = NSMakeSize(860, 600);
    [self.window center];
    // Restores the last size and position, if any, and saves them as they change.
    [self.window setFrameAutosaveName:@"MacStream"];
    [self buildOverview];
    [self applyAppSettings];
    [self showPage:[self rowForTitle:[NSUserDefaults.standardUserDefaults stringForKey:@"LastPage"] ?: @"Home"]];
    [self.window makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
    [self offerCrashReport];
}

- (void)offerCrashReport {
    char *link = macstream_crash_report_url();
    NSString *report = [NSString stringWithUTF8String:link];
    free(link);
    if (!report.length) return;
    NSAlert *alert = [NSAlert new];
    alert.messageText = @"MacStream quit unexpectedly last time";
    alert.informativeText = @"Report it on GitHub to help fix it. The issue opens in your browser with the error filled in and any VIN removed, so you can read and edit it before submitting.";
    [alert addButtonWithTitle:@"Report on GitHub…"];
    [alert addButtonWithTitle:@"Not Now"];
    [alert beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response) {
        if (response == NSAlertFirstButtonReturn) [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:report]];
    }];
}

- (NSArray<NSToolbarItemIdentifier> *)toolbarDefaultItemIdentifiers:(NSToolbar *)toolbar {
    return @[NSToolbarToggleSidebarItemIdentifier, NSToolbarSidebarTrackingSeparatorItemIdentifier,
             NSToolbarFlexibleSpaceItemIdentifier, @"session", @"search"];
}

- (NSArray<NSToolbarItemIdentifier> *)toolbarAllowedItemIdentifiers:(NSToolbar *)toolbar {
    return [self toolbarDefaultItemIdentifiers:toolbar];
}

- (NSToolbarItem *)toolbar:(NSToolbar *)toolbar itemForItemIdentifier:(NSToolbarItemIdentifier)identifier willBeInsertedIntoToolbar:(BOOL)flag {
    if ([identifier isEqualToString:@"search"]) {
        self.searchItem = [[NSSearchToolbarItem alloc] initWithItemIdentifier:identifier];
        self.searchItem.searchField.placeholderString = @"Search pages and codes";
        self.searchItem.searchField.accessibilityLabel = @"Search pages and codes";
        self.searchItem.searchField.target = self;
        self.searchItem.searchField.action = @selector(globalSearchChanged:);
        self.searchItem.searchField.delegate = self;
        self.searchItem.preferredWidthForSearchField = 280;
        NSMenu *menu = [NSMenu new];
        NSArray *recents = @[@[@"Recent Searches", @(NSSearchFieldRecentsTitleMenuItemTag)], @[@"", @(NSSearchFieldRecentsMenuItemTag)],
                             @[@"No Recent Searches", @(NSSearchFieldNoRecentsMenuItemTag)], @[@"Clear Recent Searches", @(NSSearchFieldClearRecentsMenuItemTag)]];
        for (NSArray *item in recents) [menu addItemWithTitle:item[0] action:nil keyEquivalent:@""].tag = [item[1] integerValue];
        [menu addItem:NSMenuItem.separatorItem];
        for (NSString *tip in @[@"Narrow a search:", @"code:P0420", @"module:engine"]) [menu addItemWithTitle:tip action:nil keyEquivalent:@""].enabled = NO;
        self.searchItem.searchField.searchMenuTemplate = menu;
        self.searchItem.searchField.recentsAutosaveName = @"MacStreamRecentSearches";
        return self.searchItem;
    }
    NSToolbarItem *item = [[NSToolbarItem alloc] initWithItemIdentifier:identifier];
    item.view = self.demoButton;
    item.label = @"Session";
    return item;
}

// Both the sidebar and the Customize option list use these; option rows are titles without icons.
- (NSDictionary *)tableView:(NSTableView *)tableView item:(NSInteger)row {
    if (tableView == self.sessionsTable) {
        NSDictionary *session = self.sessions[row];
        NSString *title = [session[@"Demo"] boolValue] ? [String(session[@"Title"]) stringByAppendingString:@" · Demo"] : String(session[@"Title"]);
        if (String(session[@"Name"]).length) title = [NSString stringWithFormat:@"%@ · %@", session[@"Name"], title];
        return @{@"title": title, @"subtitle": [NSString stringWithFormat:@"%@ · %@", DisplayTime(String(session[@"Time"])), String(session[@"Summary"])]};
    }
    if (tableView == self.moduleTable) return self.moduleRows[row];
    if (tableView == self.readingTable) return self.readingRows[row];
    return tableView == self.sidebar ? self.pages[row] : @{@"title": String(self.settingsEntries[row][@"title"])};
}
- (NSInteger)numberOfRowsInTableView:(NSTableView *)tableView {
    if (tableView == self.sessionsTable) return self.sessions.count;
    if (tableView == self.moduleTable) return self.moduleRows.count;
    if (tableView == self.readingTable) return self.readingRows.count;
    return tableView == self.sidebar ? self.pages.count : self.settingsEntries.count;
}
// Saved Data compares at most two sessions: a third pick replaces all but the most recent one.
- (NSIndexSet *)tableView:(NSTableView *)tableView selectionIndexesForProposedSelection:(NSIndexSet *)proposed {
    if (tableView != self.sessionsTable || proposed.count <= 2) return proposed;
    NSMutableIndexSet *added = [proposed mutableCopy];
    [added removeIndexes:tableView.selectedRowIndexes];
    NSMutableIndexSet *kept = [NSMutableIndexSet indexSetWithIndex:added.count ? added.firstIndex : proposed.lastIndex];
    if (tableView.selectedRow >= 0) [kept addIndex:tableView.selectedRow];
    return kept;
}
- (BOOL)tableView:(NSTableView *)tableView isGroupRow:(NSInteger)row { return [self tableView:tableView item:row][@"group"] != nil; }
- (BOOL)tableView:(NSTableView *)tableView shouldSelectRow:(NSInteger)row { return [self tableView:tableView item:row][@"group"] == nil; }

- (NSView *)tableView:(NSTableView *)tableView viewForTableColumn:(NSTableColumn *)column row:(NSInteger)row {
    NSDictionary *page = [self tableView:tableView item:row];
    // textField and imageView are weak outlets, so keep strong locals until the stack view owns them.
    NSTableCellView *cell = [NSTableCellView new];
    NSTextField *text = [NSTextField labelWithString:page[@"group"] ?: page[@"title"]];
    text.lineBreakMode = NSLineBreakByTruncatingTail;
    text.toolTip = text.stringValue;
    [text setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSView *labels = text;
    if (page[@"subtitle"]) {
        NSTextField *subtitle = Label(page[@"subtitle"], 11, NSFontWeightRegular, NSColor.secondaryLabelColor);
        subtitle.lineBreakMode = NSLineBreakByTruncatingTail;
        [subtitle setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
        labels = Stack(NSUserInterfaceLayoutOrientationVertical, 1, @[text, subtitle]);
    }
    NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 7, @[labels]);
    cell.textField = text;
    if (page[@"symbol"]) {
        NSImageView *icon = [NSImageView imageViewWithImage:[NSImage imageWithSystemSymbolName:page[@"symbol"] accessibilityDescription:nil]];
        [icon.widthAnchor constraintEqualToConstant:18].active = YES;
        // The row's text names the page; the symbol's own description is noise. NSImageView answers through its cell.
        icon.accessibilityElement = NO;
        icon.cell.accessibilityElement = NO;
        [line insertArrangedSubview:icon atIndex:0];
        cell.imageView = icon;
    }
    line.translatesAutoresizingMaskIntoConstraints = NO;
    [cell addSubview:line];
    [NSLayoutConstraint activateConstraints:@[
        [line.leadingAnchor constraintEqualToAnchor:cell.leadingAnchor constant:2],
        [line.trailingAnchor constraintLessThanOrEqualToAnchor:cell.trailingAnchor],
        [line.centerYAnchor constraintEqualToAnchor:cell.centerYAnchor],
    ]];
    return cell;
}

- (void)tableViewSelectionDidChange:(NSNotification *)notification {
    if (notification.object == self.sessionsTable) {
        [self updateSavedDetail];
        return;
    }
    if (notification.object == self.settingsTable) {
        if (self.settingsTable.selectedRow < 0) return;
        self.selectedSettingRow = self.settingsTable.selectedRow;
        [self updateTundraSettings];
        return;
    }
    if (notification.object == self.moduleTable) {
        NSInteger selected = self.moduleTable.selectedRow;
        if (selected < 0 || [self.moduleRows[selected][@"category"] isEqual:self.moduleCategory]) return;
        self.moduleCategory = self.moduleRows[selected][@"category"];
        [self showModuleGroups];
        return;
    }
    if (notification.object == self.readingTable) {
        [self updateModuleRead];
        return;
    }
    NSInteger row = self.sidebar.selectedRow;
    if (row >= 0 && row != self.pageRow) [self showPage:row];
}

- (NSInteger)rowForTitle:(NSString *)title {
    return [self.pages indexOfObjectPassingTest:^BOOL(NSDictionary *page, NSUInteger index, BOOL *stop) {
        return [page[@"title"] isEqualToString:title];
    }];
}

- (void)rebuildGoMenu {
    while (self.goMenu.numberOfItems > 2) [self.goMenu removeItemAtIndex:2];
    NSInteger shortcut = 1;
    for (NSInteger row = 0; row < (NSInteger)self.pages.count; row++) {
        if (!self.pages[row][@"title"]) continue;
        NSString *key = shortcut <= 9 ? [NSString stringWithFormat:@"%ld", (long)shortcut++] : @"";
        [self.goMenu addItemWithTitle:self.pages[row][@"title"] action:@selector(goToPage:) keyEquivalent:key].tag = row;
    }
}

- (NSDictionary *)vinInfo {
    NSString *vin = String(self.state[@"VIN"]);
    if (![vin isEqualToString:self.decodedVIN]) {
        self.decodedVIN = vin;
        char *json = macstream_decode_vin((char *)vin.UTF8String);
        NSData *data = [NSData dataWithBytes:json length:strlen(json)];
        free(json);
        self.decodedInfo = Fields([NSJSONSerialization JSONObjectWithData:data options:0 error:NULL]);
    }
    return self.decodedInfo;
}

- (BOOL)canChangeVehicle {
    return ![self.state[@"Busy"] boolValue] && ![self.state[@"Live"] boolValue] &&
        ![Fields(self.state[@"ActiveTest"])[@"Running"] boolValue] &&
        !([self.state[@"Connected"] boolValue] && [self.state[@"Demo"] boolValue]);
}

- (NSString *)vehicleProfile {
    if (![self.state[@"Connected"] boolValue]) return self.previewProfile ?: @"standard";
    if ([self.state[@"Demo"] boolValue]) return @"tundra";
    NSString *profile = String(self.state[@"Profile"]);
    return [profile isEqualToString:@"other"] || [profile isEqualToString:@"tundra"] ? profile : @"standard";
}

- (void)requestProfile:(NSString *)profile forVIN:(NSString *)vin {
    macstream_action("vehicle-profile", (char *)profile.UTF8String, (char *)vin.UTF8String, "", "");
}

- (void)observeVehicle {
    BOOL connected = [self.state[@"Connected"] boolValue];
    if (connected || [self.state[@"Busy"] boolValue]) self.previewProfile = nil;
    NSString *vin = String(self.state[@"VIN"]);
    if (!connected || [self.state[@"Demo"] boolValue] || ![vin isEqualToString:self.handledVIN]) self.handledVIN = nil;
    if (!connected || self.handledVIN || ![self canChangeVehicle] || ![[self vinInfo][@"Valid"] boolValue]) return;

    NSString *stored = [NSUserDefaults.standardUserDefaults stringForKey:[@"VehicleProfile." stringByAppendingString:vin]];
    if ([[self vinInfo][@"CheckDigitOK"] boolValue] && [@[@"standard", @"other", @"tundra"] containsObject:stored]) {
        self.handledVIN = vin;
        [self requestProfile:stored forVIN:vin];
    } else if (self.vehicleSheet || !self.window.attachedSheet) {
        self.handledVIN = vin;
        if (!self.vehicleSheet) [self selectVehicle:nil];
    }
}

// Shows the Tundra pages only for the Tundra profile. Returns YES when it had to show a page again.
- (BOOL)applyVehicleProfile {
    BOOL tundra = [[self vehicleProfile] isEqualToString:@"tundra"];
    if (tundra == self.tundraShown) return NO;
    self.tundraShown = tundra;
    NSString *current = self.pageRow >= 0 && self.tab != 4 ? self.pages[self.pageRow][@"title"] : nil;
    self.pages = Pages(tundra);
    self.searchResults = nil;
    self.searchRows = nil;
    if (self.tab == 2) self.scroll.documentView = nil; // Rebuild the trip card even when readings are frozen.
    for (NSView *row in self.tundraShortcuts) row.hidden = !tundra;
    [self rebuildGoMenu];
    [self.sidebar deselectAll:nil];
    [self.sidebar reloadData];
    self.pageRow = -1;
    [self showPage:current ? [self rowForTitle:current] : 0];
    return YES;
}

- (void)showPage:(NSInteger)row {
    // A row from before the Tundra pages were hidden falls back to Home.
    if (row < 0 || row >= (NSInteger)self.pages.count || !self.pages[row][@"title"]) row = 0;
    NSDictionary *page = self.pages[row];
    self.pageRow = row;
    self.tab = [page[@"tab"] integerValue];
    self.tundraSection = [page[@"section"] integerValue];
    self.window.subtitle = self.tab == 3 ? [@"2023 Tundra · " stringByAppendingString:page[@"title"]] : page[@"title"];
    [NSUserDefaults.standardUserDefaults setObject:page[@"title"] forKey:@"LastPage"];
    macstream_action("page", (char *)[page[@"title"] UTF8String], "", "", "");
    if (self.sidebar.selectedRow != row) [self.sidebar selectRowIndexes:[NSIndexSet indexSetWithIndex:row] byExtendingSelection:NO];
    self.searchItem.searchField.stringValue = @"";
    [self render];
    if (self.tab == 3) [self tundraSectionChanged:nil];
}

- (void)goToPage:(id)sender { [self showPage:[sender tag]]; }

// Signal list, catalog and vehicle options, plus the ID maps that link them to each other.
- (void)loadReferenceData {
    if (self.signalEntries) return;
    self.signalEntries = JSONItems(macstream_signals());
    self.catalogEntries = JSONItems(macstream_catalog());
    self.settingsEntries = JSONItems(macstream_settings());
    self.settingDrafts = [NSMutableDictionary new];
    NSMutableDictionary *signals = [NSMutableDictionary new];
    for (NSDictionary *entry in self.signalEntries) signals[RecordKey(String(entry[@"ecu"]), String(entry[@"id"]))] = entry;
    self.signalsByKey = signals;
    self.signalHistory = [NSMutableDictionary new];
    NSMutableDictionary *catalog = [NSMutableDictionary new];
    for (NSDictionary *entry in self.catalogEntries) catalog[RecordKey(String(entry[@"system"]), String(entry[@"id"]))] = String(entry[@"title"]);
    self.catalogTitles = catalog;
    NSMutableDictionary *settings = [NSMutableDictionary new];
    [self.settingsEntries enumerateObjectsUsingBlock:^(NSDictionary *entry, NSUInteger index, BOOL *stop) {
        NSUInteger did = [entry[@"did"] unsignedIntegerValue];
        if (did) settings[[NSString stringWithFormat:@"0x%04lX", (unsigned long)did]] = @(index);
    }];
    self.settingIndexes = settings;
}

- (LinkButton *)link:(NSString *)symbol label:(NSString *)label to:(NSDictionary *)destination {
    LinkButton *button = [LinkButton buttonWithImage:[NSImage imageWithSystemSymbolName:symbol accessibilityDescription:nil]
        target:self action:@selector(openLink:)];
    button.bordered = NO;
    button.destination = destination;
    button.toolTip = label;
    button.accessibilityLabel = label;
    [button.widthAnchor constraintEqualToConstant:20].active = YES;
    return button;
}

- (void)openLink:(LinkButton *)sender { [self openDestination:sender.destination]; }

- (void)openDestination:(NSDictionary *)destination {
    [self showPage:[destination[@"row"] integerValue]];
    NSNumber *select = destination[@"select"];
    if (select && select.integerValue < self.settingsTable.numberOfRows)
        [self.settingsTable selectRowIndexes:[NSIndexSet indexSetWithIndex:select.integerValue] byExtendingSelection:NO];
    NSString *filter = destination[@"filter"];
    if (!filter) return;
    if (self.tundraSection == 3) {
        [self.catalogKind selectItemWithTitle:destination[@"catalogKind"] ?: @"Highlights"];
        [self.catalogProfile selectItemAtIndex:0];
        [self fillCatalogModules];
        self.catalogSearch.stringValue = filter;
        [self filterTundraCatalog];
    } else if (self.tundraSection == 5) {
        self.signalMapFilter.stringValue = filter;
        [self signalMapFilterChanged:nil];
        if (destination[@"record"]) [self showRecord:destination[@"record"]];
    }
}

- (void)focusSearch:(id)sender { [self.searchItem beginSearchInteraction]; }

- (void)runHealthCheck:(id)sender {
    [self showPage:[self rowForTitle:@"Trouble Codes"]];
    [self scanModules:nil];
}

- (void)globalSearchChanged:(NSSearchField *)sender {
    NSString *query = Trimmed(sender.stringValue);
    if (!query.length) {
        if (self.tab == 4) [self showPage:self.returnRow];
        return;
    }
    if (self.tab != 4) {
        self.returnRow = self.pageRow;
        self.pageRow = -1;
        [self.sidebar deselectAll:nil];
    }
    self.tab = self.previousTab = 4;
    self.window.subtitle = @"Search";
    [self.page removeFromSuperview];
    NSScrollView *scroll = Scroller();
    self.page = scroll;
    Fill(self.host, self.page, 0, 0);
    [self.host layoutSubtreeIfNeeded];
    SetDocument(scroll, [self searchResultsFor:query]);
    [self highlightSearchResult:0];
}

// "code:", "did:" (or "id:") and "module:" limit the search to one field; anything else searches everything.
- (NSView *)searchResultsFor:(NSString *)typed {
    NSString *query = typed, *scope = nil;
    NSRange colon = [typed rangeOfString:@":"];
    if (colon.location != NSNotFound) {
        NSString *prefix = [typed substringToIndex:colon.location].lowercaseString;
        if ([@[@"code", @"did", @"id", @"module"] containsObject:prefix]) {
            scope = [prefix isEqualToString:@"id"] ? @"did" : prefix;
            query = Trimmed([typed substringFromIndex:colon.location + 1]);
        }
    }
    // The text to match for the active scope, or nil when this kind of result has no such field.
    NSString *(^pick)(NSString *, NSString *, NSString *, NSString *) = ^NSString *(NSString *all, NSString *code, NSString *did, NSString *module) {
        if (!scope) return all;
        if ([scope isEqualToString:@"code"]) return code;
        return [scope isEqualToString:@"did"] ? did : module;
    };
    BOOL (^hit)(NSString *) = ^BOOL(NSString *text) { return text && Matches(text, query); };
    NSMutableArray *sections = [NSMutableArray new];
    NSMutableArray *found = [NSMutableArray new];
    void (^section)(NSString *) = ^(NSString *name) {
        if (found.count) [sections addObject:@[name, [found copy], @(found.count)]];
        [found removeAllObjects];
    };
    [self.pages enumerateObjectsUsingBlock:^(NSDictionary *page, NSUInteger row, BOOL *stop) {
        if (page[@"title"] && hit(pick([NSString stringWithFormat:@"%@ %@ %@", page[@"title"], page[@"summary"], page[@"keywords"]], nil, nil, nil)))
            [found addObject:@{@"title": page[@"title"], @"detail": page[@"summary"], @"row": @(row)}];
    }];
    section(@"Pages");
    // Actions run from the keyboard; each is offered only when it can run now.
    BOOL connected = [self.state[@"Connected"] boolValue], busy = [self.state[@"Busy"] boolValue];
    BOOL demo = connected && [self.state[@"Demo"] boolValue], wican = connected && [self.state[@"WiCAN"] boolValue];
    NSArray *actions = @[
        @[@"Run Health Check", @"Read trouble codes for the selected profile.", @"runHealthCheck:", @(connected && !busy), @""],
        @[@"Read All Signal Map Records", @"Read every Data List record with service 0x22.", @"readSignalMap:", @((wican || demo) && !busy), @"Signal Map"],
        @[[self.state[@"Live"] boolValue] ? @"Pause Live Data" : @"Start Live Data", @"Graph the readings the powertrain ECU advertises.", @"toggleLive:", @(connected && !busy), @"Live Data"],
        @[@"Read ECU Evidence", @"Run the read-only Main Body comparisons.", @"readControlEvidence:", @(wican && !busy), @"ECU Evidence"],
        @[@"Clear Trouble Codes…", @"Erase codes after a confirmation, then scan again.", @"showClearCodes:", @(connected && !busy && [self clearGroups].count), @"Trouble Codes"],
        @[@"Read Readiness Monitors", @"See which emissions monitors have completed.", @"readReadiness:", @(connected && !busy), @"Utilities"],
        @[@"Read Emissions Test Results", @"See each emissions self-test's value and limits.", @"readMonitorTests:", @(connected && !busy), @"Utilities"],
        @[@"Read Calibration IDs", @"See the powertrain ECU's software calibration IDs.", @"readCalibrations:", @(connected && !busy), @"Utilities"],
        @[@"Check CAN Bus", @"Listen for 10 seconds and count frames per ID.", @"checkBus:", @((wican || demo) && !busy), @"Utilities"],
        @[@"Copy Diagnostic Report", @"Copy the last module scan as text.", @"copyReport:", @([self savedFile:@"scan"] != nil), @""],
        @[@"Select Vehicle…", @"Choose Standard OBD-II, Legacy UDS or 2023 Toyota Tundra and check the VIN.", @"selectVehicle:", @([self canChangeVehicle]), @""],
        @[@"Settings…", @"Default adapter, units, Live Data refresh and logging.", @"showSettings:", @YES, @""],
        @[connected ? @"Disconnect" : @"Try Demo", connected ? @"End the vehicle session." : @"Simulate a 2023 Toyota Tundra.", @"demoOrDisconnect:", @(!busy), @""],
    ];
    for (NSArray *action in actions) {
        if ([action[4] length] && [self rowForTitle:action[4]] == NSNotFound) continue; // a hidden Tundra page
        if ([action[3] boolValue] && hit(pick([NSString stringWithFormat:@"%@ %@ action", action[0], action[1]], nil, nil, nil))) {
            NSMutableDictionary *result = [@{@"title": action[0], @"detail": action[1], @"action": action[2]} mutableCopy];
            if ([action[4] length]) result[@"row"] = @([self rowForTitle:action[4]]);
            [found addObject:result];
        }
    }
    section(@"Actions");
    NSInteger codes = [self rowForTitle:@"Trouble Codes"];
    for (NSDictionary *module in Items(self.state[@"Modules"])) {
        for (NSDictionary *code in Items(module[@"Codes"])) {
            NSString *name = String(code[@"Code"]), *detail = [NSString stringWithFormat:@"%@  ·  %@", String(module[@"Name"]), String(code[@"Status"])];
            NSString *meaning = [name stringByAppendingFormat:@" %@", String(code[@"Detail"])];
            if (hit(pick([meaning stringByAppendingFormat:@" %@", detail], meaning, nil, String(module[@"Name"]))))
                [found addObject:@{@"title": name, @"detail": detail, @"row": @(codes)}];
        }
    }
    section(@"Trouble codes from the last scan");
    if (self.tundraShown) {
        [self loadReferenceData];
        NSInteger customize = [self rowForTitle:@"Customize"];
        [self.settingsEntries enumerateObjectsUsingBlock:^(NSDictionary *entry, NSUInteger index, BOOL *stop) {
            NSString *title = String(entry[@"title"]), *group = String(entry[@"group"]);
            NSUInteger did = [entry[@"did"] unsignedIntegerValue];
            NSString *identifier = did ? [NSString stringWithFormat:@"0x%04lX", (unsigned long)did] : String(entry[@"reference"]);
            if (hit(pick([NSString stringWithFormat:@"%@ %@ %@ %@", title, group, identifier, String(entry[@"description"])], nil, identifier, nil)))
                [found addObject:@{@"title": title, @"detail": [NSString stringWithFormat:@"Customize  ·  %@  ·  %@", group, identifier],
                                   @"row": @(customize), @"select": @(index)}];
        }];
        section(@"Vehicle options");
        NSInteger signals = [self rowForTitle:@"Signal Map"];
        for (NSDictionary *entry in self.signalEntries) {
            NSString *identifier = String(entry[@"id"]), *ecu = String(entry[@"ecu"]);
            NSString *detail = [NSString stringWithFormat:@"%@  ·  %@", ecu, identifier];
            if (hit(pick([NSString stringWithFormat:@"%@ %@ %@ %@", String(entry[@"name"]), detail, String(entry[@"status"]), String(entry[@"entity"])], nil, identifier, ecu)))
                [found addObject:@{@"title": String(entry[@"name"]), @"detail": detail, @"row": @(signals),
                                   @"filter": [NSString stringWithFormat:@"%@ %@", ecu, identifier], @"record": RecordKey(ecu, identifier),
                                   @"chip": String(entry[@"status"])}];
        }
        section(@"Signal Map records");
        NSInteger catalog = [self rowForTitle:@"Catalog"];
        for (NSDictionary *entry in self.catalogEntries) {
            NSString *identifier = String(entry[@"id"]), *system = String(entry[@"system"]);
            NSString *detail = [NSString stringWithFormat:@"%@  ·  %@  ·  %@", system, String(entry[@"kind"]), identifier];
            if (hit(pick([NSString stringWithFormat:@"%@ %@ %@", String(entry[@"title"]), detail, String(entry[@"status"])], nil, identifier, system)))
                [found addObject:@{@"title": String(entry[@"title"]), @"detail": detail, @"row": @(catalog),
                                   @"filter": String(entry[@"title"]), @"chip": String(entry[@"status"])}];
        }
        section(@"Catalog highlights");
        if (![scope isEqual:@"code"]) {
            NSDictionary *page = CatalogPage(query, @"", scope, 0, 0, 0);
            for (NSDictionary *entry in Items(page[@"Rows"])) {
                [found addObject:@{@"title": entry[@"Title"], @"detail": entry[@"Detail"], @"row": @(catalog),
                                   @"filter": entry[@"Key"], @"catalogKind": entry[@"Kind"]}];
            }
            if (found.count) [sections addObject:@[@"Catalog fields and Active Tests", found, page[@"Total"]]];
        }
    }

    self.searchResults = [NSMutableArray new];
    self.searchRows = [NSMutableArray new];
    NSStackView *list = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    NSUInteger total = 0;
    for (NSArray *group in sections) total += [group[2] unsignedIntegerValue];
    FullWidth(list, Label([NSString stringWithFormat:@"%lu %@ for “%@”", (unsigned long)total, total == 1 ? @"result" : @"results", typed],
        20, NSFontWeightSemibold, NSColor.labelColor));
    if (!total) FullWidth(list, Note(self.tundraShown
        ? @"Try a module, code or record ID. Narrow a search with code:, did: or module:, as in did:0x101A."
        : @"Try a page, action or trouble code. Narrow a search with code:P0420 or module:engine."));
    NSUInteger limit = 25;
    for (NSArray *group in sections) {
        NSArray *items = group[1];
        NSUInteger matches = [group[2] unsignedIntegerValue];
        NSTextField *heading = Label([NSString stringWithFormat:@"%@  ·  %lu", group[0], (unsigned long)matches],
            12, NSFontWeightSemibold, NSColor.secondaryLabelColor);
        [list addArrangedSubview:heading];
        [list setCustomSpacing:14 afterView:list.arrangedSubviews[list.arrangedSubviews.count - 2]];
        for (NSDictionary *result in [items subarrayWithRange:NSMakeRange(0, MIN(items.count, limit))]) {
            NSTextField *title = Label(result[@"title"], 13, NSFontWeightMedium, NSColor.labelColor);
            title.lineBreakMode = NSLineBreakByTruncatingTail;
            [title setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
            NSTextField *detail = Label(result[@"detail"], 11, NSFontWeightRegular, NSColor.secondaryLabelColor);
            detail.lineBreakMode = NSLineBreakByTruncatingTail;
            [detail setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
            NSStackView *labels = Stack(NSUserInterfaceLayoutOrientationVertical, 2, @[title, detail]);
            [labels setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
            NSButton *open = [NSButton buttonWithImage:[NSImage imageWithSystemSymbolName:@"chevron.right" accessibilityDescription:nil]
                target:self action:@selector(openSearchResult:)];
            open.bordered = NO;
            open.tag = self.searchResults.count;
            open.accessibilityLabel = [@"Open " stringByAppendingString:result[@"title"]];
            NSView *card = Card(Stack(NSUserInterfaceLayoutOrientationHorizontal, 10, @[labels, Spacer(), EvidenceCell(result[@"chip"]), open]));
            [card addGestureRecognizer:[[NSClickGestureRecognizer alloc] initWithTarget:self action:@selector(openSearchResult:)]];
            [self.searchResults addObject:result];
            [self.searchRows addObject:card];
            FullWidth(list, card);
        }
        if (matches > limit) FullWidth(list, Note([NSString stringWithFormat:@"%lu more. Add another word to narrow the search.", (unsigned long)(matches - limit)]));
    }
    return list;
}

- (void)openSearchResult:(id)sender {
    [self openSearchResultAt:[sender isKindOfClass:NSGestureRecognizer.class] ? [self.searchRows indexOfObject:[sender view]] : (NSUInteger)[sender tag]];
}

- (void)openSearchResultAt:(NSUInteger)index {
    if (index >= self.searchResults.count) return;
    // A search that led somewhere is worth keeping in the field's Recent Searches menu.
    NSSearchField *field = self.searchItem.searchField;
    NSString *query = Trimmed(field.stringValue);
    NSMutableArray *recent = [NSMutableArray arrayWithObject:query];
    for (NSString *previous in field.recentSearches) if (![previous isEqualToString:query] && recent.count < 8) [recent addObject:previous];
    field.recentSearches = recent;
    NSDictionary *result = self.searchResults[index];
    if (!result[@"action"]) {
        [self openDestination:result];
        return;
    }
    if (result[@"row"]) [self showPage:[result[@"row"] integerValue]];
    else if (self.tab == 4) [self showPage:self.returnRow];
    [NSApp sendAction:NSSelectorFromString(result[@"action"]) to:self from:nil];
}

- (void)highlightSearchResult:(NSInteger)index {
    if (!self.searchRows.count) return;
    self.searchSelection = MAX(0, MIN(index, (NSInteger)self.searchRows.count - 1));
    [self.searchRows enumerateObjectsUsingBlock:^(NSView *card, NSUInteger i, BOOL *stop) {
        ((NSBox *)card).borderColor = (NSInteger)i == self.searchSelection ? NSColor.controlAccentColor : NSColor.separatorColor;
        ((NSBox *)card).borderWidth = (NSInteger)i == self.searchSelection ? 2 : 1;
    }];
    NSView *card = self.searchRows[self.searchSelection];
    [card scrollRectToVisible:card.bounds];
}

// Up and Down move through search results and Return opens the highlighted one, so the search field works as a command palette.
- (BOOL)control:(NSControl *)control textView:(NSTextView *)textView doCommandBySelector:(SEL)command {
    if (control != self.searchItem.searchField || self.tab != 4 || !self.searchRows.count) return NO;
    if (command == @selector(moveDown:) || command == @selector(moveUp:)) {
        [self highlightSearchResult:self.searchSelection + (command == @selector(moveDown:) ? 1 : -1)];
        return YES;
    }
    if (command == @selector(insertNewline:)) {
        [self openSearchResultAt:self.searchSelection];
        return YES;
    }
    return NO;
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender { return YES; }

- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    [self send:@"quit"];
    return NSTerminateLater;
}

- (void)send:(NSString *)action {
    NSString *driver = self.driver.selectedItem.representedObject;
    macstream_action((char *)action.UTF8String,
        (char *)driver.UTF8String,
        (char *)self.path.stringValue.UTF8String, (char *)self.port.stringValue.UTF8String,
        (char *)self.address.stringValue.UTF8String);
}

- (void)buildOverview {
    NSUserDefaults *settings = NSUserDefaults.standardUserDefaults;
    self.adapterInfo = Label(@"", 15, NSFontWeightMedium, NSColor.labelColor);
    self.vehicleInfo = Label(@"", 15, NSFontWeightRegular, NSColor.secondaryLabelColor);
    self.vehicleInfo.font = [NSFont monospacedSystemFontOfSize:15 weight:NSFontWeightRegular];
    self.details = Note(@"");
    self.driver = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:NO];
    self.driver.accessibilityLabel = @"Adapter";
    [self.driver addItemsWithTitles:@[@"WiCAN Pro · Local network", @"J2534 · OpenPort 2.0 / CAN", @"Mini-VCI · libMVCI / K-line", @"Veepeak OBDCheck BLE · Bluetooth LE"]];
    self.driver.itemArray[0].representedObject = @"wican";
    self.driver.itemArray[1].representedObject = @"can";
    self.driver.itemArray[2].representedObject = @"kwp";
    self.driver.itemArray[3].representedObject = @"elm";
    NSString *savedDriver = [settings stringForKey:@"Driver"];
    if (!savedDriver && [settings objectForKey:@"KLine"]) {
        savedDriver = [settings boolForKey:@"KLine"] ? @"kwp" : @"can";
    }
    for (NSMenuItem *item in self.driver.itemArray) {
        if ([item.representedObject isEqual:savedDriver]) [self.driver selectItem:item];
    }
    self.driver.target = self;
    self.driver.action = @selector(driverChanged:);
    self.path = [NSTextField textFieldWithString:@""];
    [self.path setAccessibilityLabel:@"Driver library path"];
    self.choose = [NSButton buttonWithTitle:@"Choose…" target:self action:@selector(chooseDriver:)];
    self.port = [NSTextField textFieldWithString:[settings stringForKey:@"Port"] ?: @""];
    self.port.placeholderString = @"Auto-detect one /dev/cu.usbserial-* device";
    [self.port setAccessibilityLabel:@"Mini-VCI serial port"];
    self.address = [NSTextField textFieldWithString:[settings stringForKey:@"Address"] ?: @""];
    self.address.placeholderString = @"ECU address, hex (e.g. 19)";
    [self.address setAccessibilityLabel:@"K-line ECU address in hex"];
    self.kwpFields = Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[self.port, self.address]);
    [self.address.widthAnchor constraintEqualToConstant:186].active = YES;
    self.connect = [NSButton buttonWithTitle:@"Connect" target:self action:@selector(connectAdapter:)];
    self.connect.bezelColor = NSColor.controlAccentColor;
    self.connect.keyEquivalent = @"\r";
    NSStackView *form = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[CardTitle(@"Vehicle interface")]);
    FullWidth(form, self.driver);
    FullWidth(form, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[self.path, self.choose]));
    FullWidth(form, self.kwpFields);
    FullWidth(form, self.details);
    FullWidth(form, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[Spacer(), self.connect]));

    self.connectionChip = Stack(NSUserInterfaceLayoutOrientationHorizontal, 4, @[]);
    self.adapterInfo.font = [NSFont systemFontOfSize:13 weight:NSFontWeightMedium];
    self.adapterInfo.lineBreakMode = NSLineBreakByTruncatingTail;
    [self.adapterInfo setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    self.vehicleInfo.font = [NSFont monospacedSystemFontOfSize:13 weight:NSFontWeightRegular];
    self.scanInfo = Label(@"", 11, NSFontWeightRegular, NSColor.secondaryLabelColor);
    NSStackView *session = Stack(NSUserInterfaceLayoutOrientationVertical, 8, @[]);
    FullWidth(session, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[CardTitle(@"Vehicle session"), Spacer(), self.connectionChip]));
    FullWidth(session, self.adapterInfo);
    [session addArrangedSubview:self.vehicleInfo];
    self.profileInfo = Label(@"", 11, NSFontWeightRegular, NSColor.secondaryLabelColor);
    self.profileInfo.lineBreakMode = NSLineBreakByTruncatingTail;
    [self.profileInfo setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSButton *change = [NSButton buttonWithTitle:@"Select Vehicle…" target:self action:@selector(selectVehicle:)];
    self.selectVehicleButton = change;
    change.controlSize = NSControlSizeSmall;
    change.font = [NSFont systemFontOfSize:11];
    FullWidth(session, Stack(NSUserInterfaceLayoutOrientationHorizontal, 6, @[self.profileInfo, change, Spacer()]));
    [session addArrangedSubview:self.scanInfo];

    self.moduleCount = Label(@"—", 22, NSFontWeightSemibold, NSColor.labelColor);
    self.faultModuleCount = Label(@"—", 22, NSFontWeightSemibold, NSColor.labelColor);
    self.codeCount = Label(@"—", 22, NSFontWeightSemibold, NSColor.labelColor);
    self.healthScan = [NSButton buttonWithTitle:@"Run Health Check" target:self action:@selector(runHealthCheck:)];
    NSStackView *health = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(health, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[CardTitle(@"Health check"), Spacer(), self.healthScan]));
    [health addArrangedSubview:Stack(NSUserInterfaceLayoutOrientationHorizontal, 24, @[
        Stat(self.moduleCount, @"MODULES"), Stat(self.faultModuleCount, @"WITH CODES"), Stat(self.codeCount, @"TROUBLE CODES")
    ])];

    NSArray<NSDictionary *> *allPages = Pages(YES);
    NSArray *titles = [allPages valueForKey:@"title"];
    NSMutableArray<NSButton *> *shortcuts = [NSMutableArray new];
    for (NSString *title in @[@"Trouble Codes", @"Live Data", @"Data List", @"Signal Map", @"Customize", @"Catalog"]) {
        NSInteger row = [titles indexOfObject:title];
        NSButton *button = [NSButton buttonWithTitle:title image:[NSImage imageWithSystemSymbolName:allPages[row][@"symbol"] accessibilityDescription:nil]
            target:self action:@selector(goToPage:)];
        button.imagePosition = NSImageLeading;
        button.alignment = NSTextAlignmentLeft;
        button.tag = row;
        button.toolTip = allPages[row][@"summary"];
        [shortcuts addObject:button];
    }
    NSStackView *quick = Stack(NSUserInterfaceLayoutOrientationVertical, 8, @[CardTitle(@"Quick access")]);
    NSMutableArray *tundraRows = [NSMutableArray new];
    for (NSUInteger i = 0; i < shortcuts.count; i += 2) {
        NSStackView *pair = Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[shortcuts[i], shortcuts[i + 1]]);
        pair.distribution = NSStackViewDistributionFillEqually;
        FullWidth(quick, pair);
        if ([allPages[shortcuts[i].tag][@"tab"] isEqual:@3]) {
            pair.hidden = !self.tundraShown;
            [tundraRows addObject:pair];
        }
    }
    self.tundraShortcuts = tundraRows;

    NSStackView *(^Row)(NSView *, NSView *) = ^NSStackView *(NSView *left, NSView *right) {
        NSStackView *row = Stack(NSUserInterfaceLayoutOrientationHorizontal, 14, @[left, right]);
        row.distribution = NSStackViewDistributionFillEqually;
        row.alignment = NSLayoutAttributeTop;
        [left.widthAnchor constraintEqualToAnchor:right.widthAnchor].active = YES;
        for (NSView *card in row.arrangedSubviews) [card.heightAnchor constraintEqualToAnchor:row.heightAnchor].active = YES;
        return row;
    };
    self.overview = Stack(NSUserInterfaceLayoutOrientationVertical, 14, @[]);
    FullWidth(self.overview, [self buildAssistant]);
    FullWidth(self.overview, Row(Card(session), Card(health)));
    FullWidth(self.overview, Row(Card(form), Card(quick)));
    self.ecuList = Stack(NSUserInterfaceLayoutOrientationVertical, 4, @[]);
    self.renderedModules = nil;
    NSStackView *ecu = Stack(NSUserInterfaceLayoutOrientationVertical, 8, @[]);
    FullWidth(ecu, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[CardTitle(@"ECU list"), Spacer(),
        [self link:@"chevron.right" label:@"Open Trouble Codes" to:@{@"row": @([self rowForTitle:@"Trouble Codes"])}]]));
    FullWidth(ecu, self.ecuList);
    FullWidth(self.overview, Card(ecu));
    [self driverChanged:nil];
}

- (NSString *)addressPreference {
    NSString *driver = self.driver.selectedItem.representedObject;
    if ([driver isEqualToString:@"wican"]) return @"WiCANHost";
    if ([driver isEqualToString:@"kwp"]) return @"KWPPath";
    if ([driver isEqualToString:@"elm"]) return @"ELMName";
    return @"CANPath";
}

- (void)driverChanged:(id)sender {
    NSString *driver = self.driver.selectedItem.representedObject;
    BOOL kwp = [driver isEqualToString:@"kwp"], network = [driver isEqualToString:@"wican"], ble = [driver isEqualToString:@"elm"];
    self.kwpFields.hidden = !kwp;
    self.choose.hidden = network || ble;
    [self.path setAccessibilityLabel:network ? @"WiCAN address" : (ble ? @"Bluetooth adapter name" : @"Driver library path")];
    self.path.placeholderString = network ? @"WiCAN hostname or IP address" :
        (ble ? @"Adapter name (blank finds Veepeak, OBD or ELM devices)" :
        (kwp ? @"Auto-detect libMVCI.dylib" : @"Auto-detect libj2534.dylib"));
    self.path.stringValue = [NSUserDefaults.standardUserDefaults stringForKey:[self addressPreference]] ?: @"";
    [self updateOverview];
}

- (void)chooseDriver:(id)sender {
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.allowedContentTypes = @[[UTType typeWithFilenameExtension:@"dylib"]];
    panel.message = @"Choose a trusted macOS driver library for the selected adapter.";
    [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse result) {
        if (result == NSModalResponseOK && panel.URL.path) self.path.stringValue = panel.URL.path;
    }];
}

- (void)connectAdapter:(id)sender {
    NSUserDefaults *settings = NSUserDefaults.standardUserDefaults;
    [settings setObject:self.driver.selectedItem.representedObject forKey:@"Driver"];
    [settings setObject:self.path.stringValue forKey:[self addressPreference]];
    [settings setObject:self.port.stringValue forKey:@"Port"];
    [settings setObject:self.address.stringValue forKey:@"Address"];
    [self send:@"connect"];
}

- (void)demoOrDisconnect:(id)sender {
    [self send:[self.state[@"Connected"] boolValue] ? @"disconnect" : @"demo"];
}
- (void)scanModules:(id)sender { [self send:@"scan"]; }
- (void)toggleLive:(id)sender { [self send:@"live"]; }
- (void)readBody:(id)sender { [self send:@"read-body"]; }
- (void)readOpenings:(id)sender { [self send:@"read-openings"]; }
- (void)readControlEvidence:(id)sender { [self send:@"read-evidence"]; }
- (void)readSignalMap:(id)sender { [self send:@"read-signals"]; }
- (void)signalMapFilterChanged:(id)sender {
    self.renderedSignalMap = nil;
    [self updateTundraPage];
}
- (void)runTruckTest:(id)sender {
    if ([Fields(self.state[@"ActiveTest"])[@"Running"] boolValue]) {
        macstream_action("active-test-stop", "", "", "", "");
        return;
    }
    NSString *index = [self.truckTest.selectedItem.representedObject stringValue];
    if (index) macstream_action("active-test-start", "", "", "", (char *)index.UTF8String);
}
- (void)demoLampTest:(id)sender {
    [self send:[self.state[@"DemoLampRunning"] boolValue] ? @"demo-lamp-stop" : @"demo-lamp-start"];
}
- (void)changeDemoBlower:(NSSlider *)sender {
    NSInteger level = (NSInteger)(sender.doubleValue + 0.5);
    sender.integerValue = level;
    if (![self.state[@"Demo"] boolValue]) { // on the truck the slider only picks the level Run sends
        self.blowerLevel.stringValue = [NSString stringWithFormat:@"%ld / 31", (long)level];
        return;
    }
    NSString *value = [NSString stringWithFormat:@"%ld", (long)level];
    macstream_action("demo-blower", "", "", "", (char *)value.UTF8String);
}
- (NSInteger)blowerTestIndex {
    for (NSUInteger i = 0; i < self.activeTests.count; i++)
        if ([self.activeTests[i][@"Levels"] integerValue]) return i;
    return -1;
}
- (void)runBlowerTest:(id)sender {
    if ([Fields(self.state[@"ActiveTest"])[@"Running"] boolValue]) {
        macstream_action("active-test-stop", "", "", "", "");
        return;
    }
    NSString *value = [NSString stringWithFormat:@"%ld:%ld", (long)self.blowerTestIndex, (long)self.demoBlower.integerValue];
    if (self.blowerTestIndex >= 0) macstream_action("active-test-start", "", "", "", (char *)value.UTF8String);
}


// The file of the latest saved session of a kind ("scan", "signal-map" or "evidence") from this connection.
- (NSString *)savedFile:(NSString *)kind {
    NSString *file = String(Fields(self.state[@"Saved"])[kind]);
    return file.length ? file : nil;
}

// A Share pull-down for the latest saved session of a kind, or for the selected session when kind is nil.
- (NSPopUpButton *)shareMenu:(NSString *)kind {
    NSPopUpButton *menu = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:YES];
    [menu addItemWithTitle:@"Share"];
    for (NSArray *item in @[@[@"Copy Report", @"shareCopy:"], @[@"Copy for Public Issue", @"sharePublic:"], @[@"Export as PDF…", @"sharePDF:"], @[@"Export as CSV…", @"shareCSV:"]]) {
        NSMenuItem *entry = [menu.menu addItemWithTitle:item[0] action:NSSelectorFromString(item[1]) keyEquivalent:@""];
        entry.target = self;
        entry.representedObject = kind;
    }
    menu.enabled = NO;
    return menu;
}

- (NSString *)shareFileFor:(NSMenuItem *)item {
    NSString *kind = item.representedObject;
    if ([kind isEqual:@"page"]) {
        if (self.tab == 1) kind = @"scan";
        else if (self.tab == 3 && self.tundraSection == 5) kind = @"signal-map";
        else if (self.tab == 3 && self.tundraSection == 4) kind = @"evidence";
        else if (self.tab == 5) kind = nil;
        else return nil;
    }
    if (kind) return [self savedFile:kind];
    NSIndexSet *rows = self.sessionsTable.selectedRowIndexes;
    return rows.count == 1 ? String(self.sessions[rows.firstIndex][@"File"]) : nil;
}

- (BOOL)validateMenuItem:(NSMenuItem *)item {
    if (item.action == @selector(selectVehicle:)) return [self canChangeVehicle] && !self.window.attachedSheet;
    if (item.action == @selector(trashSessions:)) return [self chosenSessions].count > 0;
    if (item.action == @selector(renameSession:)) return [self chosenSessions].count == 1;
    if (item.action == @selector(shareCopy:) || item.action == @selector(sharePublic:) || item.action == @selector(sharePDF:) || item.action == @selector(shareCSV:))
        return [self shareFileFor:item] != nil;
    return YES;
}

- (NSString *)exportFile:(NSString *)file format:(NSString *)format {
    char *text = macstream_session_export((char *)file.UTF8String, (char *)format.UTF8String);
    NSString *result = [NSString stringWithUTF8String:text];
    free(text);
    return result;
}

- (void)shareFailed:(NSString *)file {
    NSAlert *alert = [NSAlert new];
    alert.messageText = @"MacStream couldn't read this saved session.";
    alert.informativeText = file ?: @"No session is selected.";
    [alert beginSheetModalForWindow:self.window completionHandler:nil];
}

- (void)shareCopy:(NSMenuItem *)item { [self copyShare:item format:@"report"]; }
- (void)sharePublic:(NSMenuItem *)item { [self copyShare:item format:@"public"]; }

- (void)copyShare:(NSMenuItem *)item format:(NSString *)format {
    NSString *file = [self shareFileFor:item];
    NSString *report = file ? [self exportFile:file format:format] : @"";
    if (!report.length) return [self shareFailed:file];
    [NSPasteboard.generalPasteboard clearContents];
    [NSPasteboard.generalPasteboard setString:report forType:NSPasteboardTypeString];
    NSMenuItem *title = item.menu.itemArray.firstObject;
    title.title = @"Copied";
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{ title.title = @"Share"; });
}

// The command palette's Copy Diagnostic Report copies the latest saved health check.
- (void)copyReport:(id)sender {
    NSString *file = [self savedFile:@"scan"];
    NSString *report = file ? [self exportFile:file format:@"report"] : @"";
    if (!report.length) return [self shareFailed:file];
    [NSPasteboard.generalPasteboard clearContents];
    [NSPasteboard.generalPasteboard setString:report forType:NSPasteboardTypeString];
}

- (void)saveExport:(NSString *)file type:(UTType *)type write:(BOOL (^)(NSURL *url, NSError **error))write {
    NSSavePanel *panel = [NSSavePanel savePanel];
    panel.allowedContentTypes = @[type];
    panel.nameFieldStringValue = [@"MacStream " stringByAppendingString:file.stringByDeletingPathExtension];
    [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response) {
        if (response != NSModalResponseOK) return;
        NSError *error = nil;
        if (write(panel.URL, &error)) return;
        if (error) [[NSAlert alertWithError:error] beginSheetModalForWindow:self.window completionHandler:nil];
        else [self shareFailed:file];
    }];
}

- (void)shareCSV:(NSMenuItem *)item {
    NSString *file = [self shareFileFor:item];
    NSString *csv = file ? [self exportFile:file format:@"csv"] : @"";
    if (!csv.length) return [self shareFailed:file];
    [self saveExport:file type:UTTypeCommaSeparatedText write:^BOOL(NSURL *url, NSError **error) {
        return [csv writeToURL:url atomically:YES encoding:NSUTF8StringEncoding error:error];
    }];
}

// Lays the text report out on letter pages with a bold title, through the print system's Save as PDF.
- (void)sharePDF:(NSMenuItem *)item {
    NSString *file = [self shareFileFor:item];
    NSString *report = file ? [self exportFile:file format:@"report"] : @"";
    if (!report.length) return [self shareFailed:file];
    [self saveExport:file type:UTTypePDF write:^BOOL(NSURL *url, NSError **error) {
        NSPrintInfo *info = [NSPrintInfo.sharedPrintInfo copy];
        info.jobDisposition = NSPrintSaveJob;
        info.dictionary[NSPrintJobSavingURL] = url;
        info.topMargin = info.bottomMargin = info.leftMargin = info.rightMargin = 48;
        info.horizontalPagination = NSPrintingPaginationModeFit;
        info.verticallyCentered = NO;
        CGFloat width = info.paperSize.width - info.leftMargin - info.rightMargin;
        NSTextView *page = [[NSTextView alloc] initWithFrame:NSMakeRect(0, 0, width, 100)];
        NSMutableAttributedString *text = [[NSMutableAttributedString alloc] initWithString:report attributes:@{
            NSFontAttributeName: [NSFont monospacedSystemFontOfSize:8.5 weight:NSFontWeightRegular], NSForegroundColorAttributeName: NSColor.blackColor}];
        // Lines that wrap keep the six-space indent of a record's reading.
        NSMutableParagraphStyle *wrap = [NSMutableParagraphStyle new];
        wrap.headIndent = [@"      " sizeWithAttributes:@{NSFontAttributeName: [NSFont monospacedSystemFontOfSize:8.5 weight:NSFontWeightRegular]}].width;
        [text addAttribute:NSParagraphStyleAttributeName value:wrap range:NSMakeRange(0, text.length)];
        NSRange title = [report lineRangeForRange:NSMakeRange(0, 0)];
        [text addAttribute:NSFontAttributeName value:[NSFont systemFontOfSize:14 weight:NSFontWeightSemibold] range:title];
        [page.textStorage setAttributedString:text];
        [page.layoutManager ensureLayoutForTextContainer:page.textContainer];
        [page setFrameSize:NSMakeSize(width, NSMaxY([page.layoutManager usedRectForTextContainer:page.textContainer]) + 8)];
        NSPrintOperation *operation = [NSPrintOperation printOperationWithView:page printInfo:info];
        operation.showsPrintPanel = NO;
        operation.showsProgressPanel = NO;
        return [operation runOperation];
    }];
}

- (void)openRecording:(NSButton *)sender {
    OpenRecording(self.window, sender);
}

- (void)buildSavedPage {
    self.sessionsTable = [NSTableView new];
    self.sessionsTable.style = NSTableViewStyleSourceList;
    self.sessionsTable.headerView = nil;
    self.sessionsTable.allowsMultipleSelection = YES;
    self.sessionsTable.backgroundColor = NSColor.clearColor;
    self.sessionsTable.rowHeight = 38;
    self.sessionsTable.columnAutoresizingStyle = NSTableViewFirstColumnOnlyAutoresizingStyle;
    [self.sessionsTable addTableColumn:[[NSTableColumn alloc] initWithIdentifier:@"session"]];
    self.sessionsTable.dataSource = self;
    self.sessionsTable.delegate = self;
    self.sessionsTable.accessibilityLabel = @"Saved sessions";
    self.sessionsTable.menu = [[NSMenu alloc] initWithTitle:@"Session"];
    [self.sessionsTable.menu addItemWithTitle:@"Rename…" action:@selector(renameSession:) keyEquivalent:@""].target = self;
    [self.sessionsTable.menu addItemWithTitle:@"Move to Trash" action:@selector(trashSessions:) keyEquivalent:@""].target = self;
    self.sessions = nil;
    self.sessionsKey = nil;
    NSScrollView *list = [NSScrollView new];
    list.documentView = self.sessionsTable;
    list.drawsBackground = NO;
    list.hasVerticalScroller = YES;
    NSView *listCard = Card(list);
    [listCard.widthAnchor constraintEqualToConstant:330].active = YES;
    self.savedDetail = Scroller();
    NSStackView *split = Stack(NSUserInterfaceLayoutOrientationHorizontal, 14, @[listCard, self.savedDetail]);
    split.alignment = NSLayoutAttributeTop;
    [listCard.heightAnchor constraintEqualToAnchor:split.heightAnchor].active = YES;
    [self.savedDetail.heightAnchor constraintEqualToAnchor:split.heightAnchor].active = YES;
    [split setHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationVertical];

    self.savedChangesOnly = [NSButton checkboxWithTitle:@"Changes only" target:self action:@selector(updateSavedDetail)];
    self.savedShare = [self shareMenu:nil];
    self.savedHint = Note(@"");
    NSStackView *body = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(body, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        Label(@"Saved Data", 20, NSFontWeightSemibold, NSColor.labelColor), Spacer(),
        [NSButton buttonWithTitle:@"Open .tse…" target:self action:@selector(openRecording:)],
        self.savedChangesOnly, self.savedShare
    ]));
    FullWidth(body, self.savedHint);
    FullWidth(body, split);
    self.page = [NSView new];
    Fill(self.page, body, 0, 0);
    Fill(self.host, self.page, 0, 0);
}

// The right-clicked session, or the selection when the menu bar or a click inside the selection asks.
- (NSArray<NSDictionary *> *)chosenSessions {
    NSInteger clicked = self.sessionsTable.clickedRow;
    // Only while the list has focus, so ⌘⌫ in a text field keeps deleting text.
    if (self.tab != 5 || !self.sessionsTable || (clicked < 0 && self.window.firstResponder != self.sessionsTable)) return @[];
    NSIndexSet *rows = clicked >= 0 && ![self.sessionsTable.selectedRowIndexes containsIndex:clicked]
        ? [NSIndexSet indexSetWithIndex:clicked] : self.sessionsTable.selectedRowIndexes;
    return [self.sessions objectsAtIndexes:rows];
}

// Moves sessions to the Trash rather than deleting them, so a mistake can be put back from Finder.
- (void)trashSessions:(id)sender {
    for (NSDictionary *session in [self chosenSessions]) {
        char *path = macstream_session_path((char *)String(session[@"File"]).UTF8String);
        NSString *file = [NSString stringWithUTF8String:path];
        free(path);
        NSError *error = nil;
        if (!file.length || ![NSFileManager.defaultManager trashItemAtURL:[NSURL fileURLWithPath:file] resultingItemURL:nil error:&error]) {
            if (error) [[NSAlert alertWithError:error] beginSheetModalForWindow:self.window completionHandler:nil];
            break;
        }
    }
    self.sessionsKey = nil;
    [self updateSavedPage];
}

// Names one session; the name shows before its kind in the list, the detail and reports.
- (void)renameSession:(id)sender {
    NSDictionary *session = [self chosenSessions].firstObject;
    if (!session) return;
    NSAlert *alert = [NSAlert new];
    alert.messageText = @"Rename Session";
    alert.informativeText = [NSString stringWithFormat:@"%@ from %@. Leave the name empty to remove it.", String(session[@"Title"]), DisplayTime(String(session[@"Time"]))];
    NSTextField *field = [NSTextField textFieldWithString:String(session[@"Name"])];
    field.placeholderString = @"Before battery replacement";
    field.accessibilityLabel = @"Session name";
    field.frame = NSMakeRect(0, 0, 280, 24);
    alert.accessoryView = field;
    [alert addButtonWithTitle:@"Rename"];
    [alert addButtonWithTitle:@"Cancel"];
    alert.window.initialFirstResponder = field;
    NSString *file = String(session[@"File"]);
    [alert beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response) {
        if (response != NSAlertFirstButtonReturn) return;
        char *error = macstream_session_rename((char *)file.UTF8String, (char *)field.stringValue.UTF8String);
        NSString *message = [NSString stringWithUTF8String:error];
        free(error);
        if (message.length) {
            NSAlert *failed = [NSAlert new];
            failed.messageText = @"Couldn't rename the session";
            failed.informativeText = message;
            [failed beginSheetModalForWindow:self.window completionHandler:nil];
        }
        self.sessionsKey = nil;
        [self updateSavedPage];
    }];
}

// Reloads the session list when a new session is saved, keeping the selection by file name.
- (void)updateSavedPage {
    NSString *key = [Fields(self.state[@"Saved"]) description];
    if (!self.sessions || ![key isEqualToString:self.sessionsKey]) {
        NSArray *selected = [self.sessions objectsAtIndexes:self.sessionsTable.selectedRowIndexes] ?: @[];
        NSArray *files = [selected valueForKey:@"File"];
        self.sessionsKey = key;
        char *json = macstream_sessions();
        self.sessions = JSONItems(json);
        [self.sessionsTable reloadData];
        NSMutableIndexSet *rows = [NSMutableIndexSet new];
        [self.sessions enumerateObjectsUsingBlock:^(NSDictionary *session, NSUInteger index, BOOL *stop) {
            if ([files containsObject:session[@"File"]]) [rows addIndex:index];
        }];
        if (!rows.count && self.sessions.count) [rows addIndex:0];
        [self.sessionsTable selectRowIndexes:rows byExtendingSelection:NO];
        [self updateSavedDetail];
    }
    NSString *error = String(self.state[@"SaveError"]);
    if (error.length) self.savedHint.stringValue = error;
}

- (void)updateSavedDetail {
    NSIndexSet *rows = self.sessionsTable.selectedRowIndexes;
    NSArray *picked = [self.sessions objectsAtIndexes:rows];
    self.savedShare.enabled = picked.count == 1;
    self.savedChangesOnly.enabled = picked.count == 2;
    NSString *hint = self.sessions.count
        ? @"MacStream saves diagnostic sessions automatically. ⌘-click a second session of the same kind to compare them. ⌘⌫ moves the selection to the Trash."
        : @"Nothing saved yet. Run a health check to save the results here with the VIN and time.";
    NSStackView *list = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    if (!picked.count) {
        if (self.sessions.count) FullWidth(list, Card(Note(@"Choose a session.")));
    } else if (picked.count == 2 && ![picked[0][@"Kind"] isEqual:picked[1][@"Kind"]]) {
        FullWidth(list, Card(Note([NSString stringWithFormat:@"A %@ and a %@ can't be compared. ⌘-click two sessions of the same kind.",
            String(picked[0][@"Title"]), String(picked[1][@"Title"])])));
    } else {
        NSString *first = String(picked[0][@"File"]), *second = picked.count > 1 ? String(picked[1][@"File"]) : @"";
        char *json = macstream_session((char *)first.UTF8String, (char *)second.UTF8String);
        NSData *data = [NSData dataWithBytes:json length:strlen(json)];
        free(json);
        NSDictionary *result = Fields([NSJSONSerialization JSONObjectWithData:data options:0 error:NULL]);
        NSDictionary *session = Fields(result[@"Session"]);
        if (String(result[@"Error"]).length) FullWidth(list, Card(Note([@"MacStream couldn't read this session: " stringByAppendingString:String(result[@"Error"])])));
        else [self insertSession:session into:list];
    }
    self.savedHint.stringValue = String(self.state[@"SaveError"]).length ? String(self.state[@"SaveError"]) : hint;
    [self.host layoutSubtreeIfNeeded];
    SetDocument(self.savedDetail, list);
}

- (void)insertSession:(NSDictionary *)session into:(NSStackView *)list {
    BOOL changedOnly = self.savedChangesOnly.enabled && self.savedChangesOnly.state == NSControlStateValueOn;
    NSStackView *header = Stack(NSUserInterfaceLayoutOrientationVertical, 4, @[]);
    NSString *name = String(session[@"Name"]);
    NSStackView *titleLine = Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[Label(name.length ? name : String(session[@"Title"]), 16, NSFontWeightSemibold, NSColor.labelColor)]);
    if ([session[@"Demo"] boolValue]) [titleLine addArrangedSubview:Chip(@"DEMO")];
    FullWidth(header, titleLine);
    NSMutableArray *facts = [NSMutableArray arrayWithObject:DisplayTime(String(session[@"Time"]))];
    if (name.length) [facts insertObject:String(session[@"Title"]) atIndex:0];
    if (String(session[@"VIN"]).length) [facts addObject:[@"VIN " stringByAppendingString:String(session[@"VIN"])]];
    if (String(session[@"Adapter"]).length) [facts addObject:String(session[@"Adapter"])];
    FullWidth(header, Note([facts componentsJoinedByString:@" · "]));
    NSString *previous = String(session[@"Previous"]);
    if (previous.length) {
        NSInteger changes = [session[@"Changes"] integerValue];
        FullWidth(header, Note([NSString stringWithFormat:@"%ld %@ compared with %@.", (long)changes,
            changes == 1 ? @"difference" : @"differences", DisplayTime(previous)]));
    }
    FullWidth(list, Card(header));
    NSString *module = nil;
    NSStackView *group = nil;
    NSUInteger shown = 0;
    for (NSDictionary *row in Items(session[@"Rows"])) {
        NSString *change = String(row[@"Change"]), *status = String(row[@"Status"]), *detail = String(row[@"Detail"]);
        if (changedOnly && !change.length) continue;
        if (!group || ![String(row[@"Module"]) isEqualToString:module]) {
            module = String(row[@"Module"]);
            group = Stack(NSUserInterfaceLayoutOrientationVertical, 4, @[]);
            FullWidth(group, Label(module.length ? module : @"Records", 14, NSFontWeightSemibold, NSColor.labelColor));
            FullWidth(list, Card(group));
        }
        NSTextField *name = Label(String(row[@"Name"]), 13, NSFontWeightRegular, NSColor.labelColor);
        name.lineBreakMode = NSLineBreakByTruncatingTail;
        name.toolTip = name.stringValue;
        [name setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
        BOOL bytes = [status isEqualToString:@"READ OK"];
        NSTextField *value = Label(bytes ? detail : status, 12, NSFontWeightRegular, NSColor.labelColor);
        if (bytes) value.font = [NSFont monospacedSystemFontOfSize:12 weight:NSFontWeightRegular];
        value.lineBreakMode = NSLineBreakByTruncatingTail;
        value.toolTip = value.stringValue;
        [value setContentCompressionResistancePriority:NSLayoutPriorityWindowSizeStayPut - 1 forOrientation:NSLayoutConstraintOrientationHorizontal];
        NSMutableArray *cells = [NSMutableArray arrayWithObjects:name, Spacer(), value, nil];
        if (String(row[@"Evidence"]).length) [cells addObject:EvidenceCell(String(row[@"Evidence"]))];
        NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, cells);
        [line.heightAnchor constraintEqualToConstant:22].active = YES;
        FullWidth(group, line);
        if (!bytes && detail.length) FullWidth(group, Note(detail));
        if (change.length) {
            NSTextField *note = Note(change);
            note.textColor = NSColor.systemOrangeColor;
            FullWidth(group, note);
        }
        shown++;
    }
    if (!shown) FullWidth(list, Card(Note(changedOnly ? @"No changes between these sessions." : @"This session has no rows.")));
}

- (void)updateOverview {
    BOOL connected = [self.state[@"Connected"] boolValue];
    BOOL enabled = !connected && ![self.state[@"Busy"] boolValue];
    self.driver.enabled = self.path.enabled = self.port.enabled = self.address.enabled = self.choose.enabled = self.connect.enabled = enabled;
    self.adapterInfo.stringValue = connected ? String(self.state[@"Adapter"]) : @"No adapter connected";
    NSString *vin = String(self.state[@"VIN"]);
    NSString *vinLabel = connected ? @"VIN  " : @"Last VIN  ";
    self.vehicleInfo.stringValue = vin.length ? [vinLabel stringByAppendingString:vin] : @"VIN unavailable";
    NSString *profile = ProfileTitle([self vehicleProfile]);
    self.profileInfo.stringValue = self.previewProfile ? [@"Preview · " stringByAppendingString:profile] : profile;
    self.selectVehicleButton.enabled = [self canChangeVehicle];
    self.selectVehicleButton.toolTip = [self.state[@"Live"] boolValue] ? @"Pause Live Data to change profiles." : nil;
    [self updateAssistant];
    ShowChip(self.connectionChip, !connected ? @"OFFLINE" : [self.state[@"Demo"] boolValue] ? @"DEMO" : @"CONNECTED");
    NSString *scanned = String(self.state[@"ScanTime"]);
    self.scanInfo.stringValue = scanned.length ? [@"Last module scan  " stringByAppendingString:DisplayTime(scanned)] : @"No module scan yet";
    NSArray *modules = Items(self.state[@"Modules"]);
    NSUInteger codes = 0, faulted = 0;
    for (NSDictionary *module in modules) {
        NSUInteger count = Items(module[@"Codes"]).count;
        codes += count;
        faulted += count > 0;
    }
    self.moduleCount.stringValue = modules.count ? @(modules.count).stringValue : @"—";
    self.faultModuleCount.stringValue = modules.count ? @(faulted).stringValue : @"—";
    self.codeCount.stringValue = modules.count ? @(codes).stringValue : @"—";
    self.codeCount.textColor = codes ? NSColor.systemOrangeColor : NSColor.labelColor;
    self.healthScan.enabled = connected && ![self.state[@"Busy"] boolValue];
    if (![modules isEqualToArray:self.renderedModules]) {
        self.renderedModules = modules;
        ClearRows(self.ecuList);
        if (!modules.count) FullWidth(self.ecuList, Note(@"Run a health check to see results for this profile."));
        NSMutableArray<NSView *> *cells = [NSMutableArray new];
        for (NSDictionary *module in modules) {
            NSUInteger count = Items(module[@"Codes"]).count;
            NSString *result = String(module[@"Result"]);
            // Result strings come from diag.result and diag.ErrNoReply.
            NSString *chip = count ? [NSString stringWithFormat:@"%lu %@", (unsigned long)count, count == 1 ? @"CODE" : @"CODES"]
                : [result isEqualToString:@"No codes reported"] ? @"OK" : [result isEqualToString:@"no ECU response"] ? @"NO RESPONSE" : @"ERROR";
            NSTextField *name = Label(String(module[@"Name"]), 13, NSFontWeightRegular, NSColor.labelColor);
            name.lineBreakMode = NSLineBreakByTruncatingTail;
            [name setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
            NSTextField *address = Label(String(module[@"Address"]), 11, NSFontWeightRegular, NSColor.secondaryLabelColor);
            address.font = [NSFont monospacedSystemFontOfSize:11 weight:NSFontWeightRegular];
            NSView *status = ChipCell(chip, 96);
            status.toolTip = result;
            NSStackView *cell = Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[name, address, Spacer(), status]);
            [cell.heightAnchor constraintEqualToConstant:24].active = YES;
            [cells addObject:cell];
        }
        for (NSUInteger i = 0; i < cells.count; i += 2) {
            NSStackView *pair = Stack(NSUserInterfaceLayoutOrientationHorizontal, 28, @[cells[i], i + 1 < cells.count ? cells[i + 1] : [NSView new]]);
            pair.distribution = NSStackViewDistributionFillEqually;
            FullWidth(self.ecuList, pair);
        }
    }
    NSString *details = String(self.state[@"Details"]);
    if (details.length == 0) {
        NSString *driver = self.driver.selectedItem.representedObject;
        if ([driver isEqualToString:@"wican"]) {
            details = @"Use your WiCAN Pro v6 local address over Wi-Fi or USB. Connect checks the adapter. Run Health Check and Start Live Data read the vehicle.";
        } else if ([driver isEqualToString:@"kwp"]) {
            details = @"Mini-VCI uses ISO 14230 K-line. Enter the physical address for your vehicle’s ECU. Coverage depends on the selected ECU.";
        } else if ([driver isEqualToString:@"elm"]) {
            details = @"Veepeak OBDCheck BLE or another ELM327 Bluetooth LE adapter. Don't pair it in System Settings, and close other OBD apps. Reads VIN, trouble codes and live OBD-II data over CAN 500 kbit/s.";
        } else {
            details = @"Use the openport-j2534 macOS driver. The Toyota CAN profile uses 11-bit addressing at 500 kbit/s.";
        }
    }
    self.details.stringValue = details;
}

- (void)buildDataPage:(BOOL)codes {
    self.scan = [NSButton buttonWithTitle:@"Scan Modules" target:self action:@selector(scanModules:)];
    self.codesShare = [self shareMenu:@"scan"];
    self.clearCodes = [NSButton buttonWithTitle:@"Clear Codes…" target:self action:@selector(showClearCodes:)];
    self.live = [NSButton buttonWithTitle:@"Start Live Data" target:self action:@selector(toggleLive:)];
    self.liveMode = [NSSegmentedControl segmentedControlWithLabels:@[@"Graph", @"Table"] trackingMode:NSSegmentSwitchTrackingSelectOne
        target:self action:@selector(liveModeChanged:)];
    self.liveMode.accessibilityLabel = @"Live Data view";
    self.liveMode.selectedSegment = [NSUserDefaults.standardUserDefaults integerForKey:@"LiveMode"];
    self.liveItems = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:YES];
    [self.liveItems addItemWithTitle:@"Items"];
    self.liveItems.toolTip = @"Choose which readings to show. MacStream remembers the choice for this vehicle.";
    self.liveItemNames = nil;
    self.liveFreeze = [NSButton buttonWithTitle:@"Freeze" target:self action:@selector(toggleFreeze:)];
    self.liveFreeze.toolTip = @"Keep the current window on screen while sampling continues.";
    self.liveRecord = [NSButton buttonWithTitle:@"Record…" target:self action:@selector(toggleRecord:)];
    self.liveRecord.toolTip = @"Write each sample to a timestamped CSV file.";
    // Fixed widths so the toolbar doesn't shift when Freeze/Resume and Record/Stop Recording swap titles.
    [self.liveFreeze.widthAnchor constraintEqualToConstant:80].active = YES;
    [self.liveRecord.widthAnchor constraintEqualToConstant:124].active = YES;
    [self.live.widthAnchor constraintEqualToConstant:130].active = YES;
    NSTextField *title = Label(codes ? @"Trouble Codes" : @"Live Data", 20, NSFontWeightSemibold, NSColor.labelColor);
    NSStackView *bar = Stack(NSUserInterfaceLayoutOrientationHorizontal, 8,
        codes ? @[title, Spacer(), self.codesShare, self.clearCodes, self.scan]
              : @[title, Spacer(), self.liveMode, self.liveItems, self.liveFreeze, self.liveRecord, self.live]);
    self.scroll = [NSScrollView new];
    self.scroll.hasVerticalScroller = YES;
    self.scroll.drawsBackground = NO;
    NSStackView *body = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(body, bar);
    self.liveHint = Note(codes ? @"Read trouble codes from the available diagnostic addresses."
                               : @"Live readings use the PIDs advertised by the connected powertrain ECU.");
    FullWidth(body, self.liveHint);
    FullWidth(body, self.scroll);
    self.page = [NSView new];
    Fill(self.page, body, 0, 0);
    Fill(self.host, self.page, 0, 0);
}

- (NSView *)tundraDataList {
    self.bodyRead = [NSButton buttonWithTitle:@"Read Main Body" target:self action:@selector(readBody:)];
    self.openingsRead = [NSButton buttonWithTitle:@"Probe Openings" target:self action:@selector(readOpenings:)];
    self.bodySnapshot = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    self.openingsSnapshot = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    self.bodyStatus = Stack(NSUserInterfaceLayoutOrientationHorizontal, 4, @[]);
    self.openingsStatus = Stack(NSUserInterfaceLayoutOrientationHorizontal, 4, @[]);
    self.renderedBody = self.renderedOpenings = nil;
    NSStackView *main = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(main, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        Label(@"Main Body", 16, NSFontWeightSemibold, NSColor.labelColor), self.bodyStatus, Spacer(), self.bodyRead
    ]));
    FullWidth(main, self.bodySnapshot);
    FullWidth(main, Note(@"Mirror, cargo and illumination are switch probes, not outputs. Change one switch, read again, then reset it and recheck."));
    NSStackView *openings = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(openings, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        Label(@"Opening probes", 16, NSFontWeightSemibold, NSColor.labelColor), self.openingsStatus, Spacer(), self.openingsRead
    ]));
    FullWidth(openings, self.openingsSnapshot);
    NSStackView *cards = Stack(NSUserInterfaceLayoutOrientationHorizontal, 14, @[Card(main), Card(openings)]);
    cards.alignment = NSLayoutAttributeTop;
    cards.distribution = NSStackViewDistributionFillEqually;
    return AtTop(cards);
}

- (NSView *)tundraActiveTests {
    if (!self.activeTests) {
        char *json = macstream_active_tests();
        self.activeTests = Items([NSJSONSerialization JSONObjectWithData:[NSData dataWithBytesNoCopy:json length:strlen(json) freeWhenDone:YES]
                                                                 options:0 error:NULL]);
    }
    self.truckTest = [NSPopUpButton new];
    self.truckTest.accessibilityLabel = @"Active Test";
    for (NSUInteger i = 0; i < self.activeTests.count; i++) {
        NSDictionary *test = self.activeTests[i];
        if ([test[@"Levels"] integerValue]) continue; // the front blower card runs level tests
        [self.truckTest addItemWithTitle:[NSString stringWithFormat:@"%@ — %@", test[@"Module"], test[@"Label"]]];
        self.truckTest.lastItem.representedObject = @(i);
    }
    self.truckTestRun = [NSButton buttonWithTitle:@"Run for 15 s" target:self action:@selector(runTruckTest:)];
    self.truckTestState = Stack(NSUserInterfaceLayoutOrientationHorizontal, 4, @[]);
    self.truckTestStatus = Note(@"");
    NSStackView *truck = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(truck, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        Label(@"Truck tests", 16, NSFontWeightSemibold, NSColor.labelColor), Spacer(), self.truckTestState
    ]));
    FullWidth(truck, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[self.truckTest, self.truckTestRun]));
    FullWidth(truck, self.truckTestStatus);

    self.lampState = Stack(NSUserInterfaceLayoutOrientationHorizontal, 4, @[]);
    self.demoLampResult = Note(@"");
    self.demoLampTest = [NSButton buttonWithTitle:@"Run Lamp Test" target:self action:@selector(demoLampTest:)];
    NSStackView *lamp = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(lamp, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        Label(@"Interior lamps", 16, NSFontWeightSemibold, NSColor.labelColor), Spacer(), self.lampState
    ]));
    FullWidth(lamp, self.demoLampResult);
    [lamp addArrangedSubview:self.demoLampTest];

    self.demoBlower = [NSSlider sliderWithValue:0 minValue:0 maxValue:31 target:self action:@selector(changeDemoBlower:)];
    self.demoBlower.continuous = NO;
    self.demoBlower.accessibilityLabel = @"Simulated front blower level";
    self.blowerLevel = Label(@"0 / 31", 14, NSFontWeightSemibold, NSColor.labelColor);
    self.blowerLevel.font = [NSFont monospacedDigitSystemFontOfSize:14 weight:NSFontWeightSemibold];
    NSStackView *blower = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(blower, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        Label(@"Front blower", 16, NSFontWeightSemibold, NSColor.labelColor), Spacer(), self.blowerLevel
    ]));
    self.blowerRun = [NSButton buttonWithTitle:@"Run for 15 s" target:self action:@selector(runBlowerTest:)];
    FullWidth(blower, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[self.demoBlower, self.blowerRun]));
    self.blowerHint = Note(@"");
    FullWidth(blower, self.blowerHint);

    NSStackView *cards = Stack(NSUserInterfaceLayoutOrientationVertical, 12, @[]);
    FullWidth(cards, Card(truck));
    FullWidth(cards, Card(lamp));
    FullWidth(cards, Card(blower));
    return AtTop(cards);
}

- (NSView *)tundraCustomize {
    [self loadReferenceData];
    self.shownSettingKey = nil;
    self.settingTitle = Note(@"");
    self.settingTitle.font = [NSFont systemFontOfSize:20 weight:NSFontWeightSemibold];
    self.settingTitle.textColor = NSColor.labelColor;
    self.settingDescription = Note(@"");
    self.settingReference = Label(@"", 11, NSFontWeightMedium, NSColor.secondaryLabelColor);
    self.settingCurrent = Note(@"");
    self.settingCurrent.font = [NSFont systemFontOfSize:13 weight:NSFontWeightMedium];
    self.settingCurrent.textColor = NSColor.labelColor;
    self.settingChoicesText = Note(@"");
    self.settingHint = Note(@"");
    self.settingChoice = [NSPopUpButton new];
    self.settingChoice.accessibilityLabel = @"New setting value";
    self.settingChoice.target = self;
    self.settingChoice.action = @selector(changeSettingChoice:);
    self.settingRead = [NSButton buttonWithTitle:@"Read Current Value" target:self action:@selector(readCustomizeSetting:)];
    self.settingApply = [NSButton buttonWithTitle:@"Apply to Truck" target:self action:@selector(applyCustomizeSetting:)];

    NSStackView *inspector = Stack(NSUserInterfaceLayoutOrientationVertical, 12, @[]);
    self.settingCatalogLink = [self link:@"books.vertical" label:@"Open in Catalog" to:@{}];
    [inspector addArrangedSubview:Stack(NSUserInterfaceLayoutOrientationHorizontal, 4, @[self.settingReference, self.settingCatalogLink])];
    FullWidth(inspector, self.settingTitle);
    FullWidth(inspector, self.settingDescription);
    FullWidth(inspector, self.settingCurrent);
    FullWidth(inspector, self.settingChoicesText);
    [inspector addArrangedSubview:self.settingChoice];
    FullWidth(inspector, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        self.settingRead, Spacer(), self.settingApply
    ]));
    FullWidth(inspector, self.settingHint);

    self.settingsTable = [NSTableView new];
    self.settingsTable.style = NSTableViewStyleSourceList;
    self.settingsTable.headerView = nil;
    self.settingsTable.allowsEmptySelection = NO;
    self.settingsTable.backgroundColor = NSColor.clearColor;
    self.settingsTable.rowHeight = 24;
    self.settingsTable.columnAutoresizingStyle = NSTableViewFirstColumnOnlyAutoresizingStyle;
    [self.settingsTable addTableColumn:[[NSTableColumn alloc] initWithIdentifier:@"setting"]];
    self.settingsTable.dataSource = self;
    self.settingsTable.delegate = self;
    self.settingsTable.accessibilityLabel = @"Vehicle options";
    NSScrollView *options = [NSScrollView new];
    options.documentView = self.settingsTable;
    options.drawsBackground = NO;
    [options.heightAnchor constraintEqualToConstant:self.settingsEntries.count * (24 + self.settingsTable.intercellSpacing.height) + 4].active = YES;
    NSStackView *list = Stack(NSUserInterfaceLayoutOrientationVertical, 8, @[CardTitle(@"Vehicle options")]);
    FullWidth(list, options);
    self.selectedSettingRow = 0;
    [self.settingsTable selectRowIndexes:[NSIndexSet indexSetWithIndex:0] byExtendingSelection:NO];
    CGFloat listWidth = 290;
    CGFloat gap = 14;
    NSView *listCard = Card(list);
    [listCard.widthAnchor constraintEqualToConstant:listWidth].active = YES;
    NSView *detailCard = Card(inspector);
    NSStackView *split = Stack(NSUserInterfaceLayoutOrientationHorizontal, gap, @[listCard, detailCard]);
    split.alignment = NSLayoutAttributeTop;
    [detailCard.widthAnchor constraintEqualToAnchor:split.widthAnchor constant:-(listWidth + gap)].active = YES;
    return AtTop(split);
}

- (NSDictionary *)selectedCustomizeSetting {
    NSInteger selection = self.selectedSettingRow;
    if (selection < 0 || selection >= (NSInteger)self.settingsEntries.count) return @{};
    return self.settingsEntries[selection];
}


- (void)changeSettingChoice:(NSPopUpButton *)sender {
    NSString *key = String([self selectedCustomizeSetting][@"key"]);
    if (!key.length || sender.indexOfSelectedItem < 0) return;
    self.settingDrafts[key] = @(sender.indexOfSelectedItem);
    [self updateTundraSettings];
}

- (void)readCustomizeSetting:(id)sender {
    NSString *key = String([self selectedCustomizeSetting][@"key"]);
    if (key.length) macstream_action("read-setting", "", "", "", (char *)key.UTF8String);
}

- (void)applyCustomizeSetting:(id)sender {
    NSString *key = String([self selectedCustomizeSetting][@"key"]);
    NSNumber *draft = self.settingDrafts[key];
    if (!key.length || !draft || !self.settingApply.enabled) return;
    if ([self.state[@"Demo"] boolValue]) {
        NSString *request = [NSString stringWithFormat:@"%@:%@", key, draft];
        macstream_action("apply-demo-setting", "", "", "", (char *)request.UTF8String);
    } else if ([key isEqualToString:@"mechanical-window-close"]) {
        macstream_action("apply-mechanical-window-close", "", "", "", (char *)draft.stringValue.UTF8String);
    }
}

- (void)updateTundraSettings {
    NSDictionary *entry = [self selectedCustomizeSetting];
    NSString *key = String(entry[@"key"]);
    if (!key.length) return;
    BOOL connected = [self.state[@"Connected"] boolValue];
    BOOL demo = connected && [self.state[@"Demo"] boolValue];
    BOOL wican = connected && [self.state[@"WiCAN"] boolValue];
    BOOL busy = [self.state[@"Busy"] boolValue];
    NSUInteger did = [entry[@"did"] unsignedIntegerValue];
    BOOL mechanicalClose = wican && [key isEqualToString:@"mechanical-window-close"];
    id value = self.state[@"MechanicalWindowClose"];
    NSNumber *liveCurrent = mechanicalClose && [value isKindOfClass:NSNumber.class] ? value : nil;
    BOOL canChoose = demo || liveCurrent != nil;
    NSArray<NSString *> *choices = Items(entry[@"choices"]);
    if (!connected) [self.settingDrafts removeAllObjects];
    if (!canChoose) [self.settingDrafts removeObjectForKey:key];
    if (![key isEqualToString:self.shownSettingKey]) {
        self.shownSettingKey = key;
        self.settingTitle.stringValue = String(entry[@"title"]);
        self.settingDescription.stringValue = String(entry[@"description"]);
        NSString *reference = did ? [NSString stringWithFormat:@"Main Body · 0x%04lX", (unsigned long)did] : String(entry[@"reference"]);
        self.settingReference.stringValue = [NSString stringWithFormat:@"%@  ·  %@", String(entry[@"group"]), reference];
        NSString *catalogTitle = did ? self.catalogTitles[RecordKey(@"Main Body", [NSString stringWithFormat:@"0x%04lX", (unsigned long)did])] : nil;
        self.settingCatalogLink.hidden = !catalogTitle;
        if (catalogTitle) self.settingCatalogLink.destination = @{@"row": @([self rowForTitle:@"Catalog"]), @"filter": catalogTitle};
        [self.settingChoice removeAllItems];
        [self.settingChoice addItemsWithTitles:choices];
        self.settingChoicesText.stringValue = [NSString stringWithFormat:@"Choices · %@", [choices componentsJoinedByString:@"  /  "]];
    }
    NSInteger current = demo ? [Fields(self.state[@"DemoSettings"])[key] integerValue] : liveCurrent.integerValue;
    NSNumber *draft = self.settingDrafts[key];
    if (draft && draft.integerValue == current) {
        [self.settingDrafts removeObjectForKey:key];
        draft = nil;
    }
    NSString *readStatus = String(Fields(self.state[@"CustomizeReads"])[key]);
    if (canChoose) {
        self.settingCurrent.stringValue = current >= 0 && current < (NSInteger)choices.count
            ? [NSString stringWithFormat:@"Current · %@%@", choices[current], demo ? @" (Demo)" : @""] : @"Current · unavailable";
        [self.settingChoice selectItemAtIndex:draft ? draft.integerValue : current];
    } else {
        self.settingCurrent.stringValue = readStatus.length ? readStatus : @"Current · unknown";
    }
    self.settingChoice.hidden = !canChoose;
    self.settingChoice.enabled = canChoose && !busy;
    self.settingChoicesText.hidden = canChoose;
    self.settingRead.hidden = demo;
    self.settingRead.enabled = wican && did != 0 && !busy;
    self.settingApply.title = demo ? @"Apply in Demo" : @"Apply to Truck";
    self.settingApply.enabled = canChoose && draft != nil && !busy;
    if (demo) {
        self.settingHint.stringValue = draft ? @"Review the new value, then apply."
            : [key isEqualToString:String(self.state[@"DemoAppliedSetting"])] ? @"Applied in Demo." : @"Demo changes last for this app session.";
    } else if (mechanicalClose) {
        self.settingHint.stringValue = draft ? @"Apply in Park with the ignition on and engine off."
            : liveCurrent ? readStatus : @"Read the truck’s current setting before making a change.";
    } else {
        if (wican && (did == 0x221B || did == 0x2275 || did == 0x2276)) {
            NSString *group = did == 0x221B ? @"Illuminated Entry" : @"Light Control";
            self.settingHint.stringValue = [NSString stringWithFormat:@"To save a baseline, change or restore: Modules → Main Body → Customize: %@. Filter by 0x%04lX, read and select the row, then choose Change Setting…", group, (unsigned long)did];
            return;
        }
        self.settingHint.stringValue = !wican ? @"Connect a WiCAN Pro v6 to read this option from the truck, or use Try Demo to try changing it."
            : did ? @"Read-only in this version." : @"Live read support is pending for this option.";
    }
}

- (NSView *)tundraEvidence {
    self.evidenceRead = [NSButton buttonWithTitle:@"Read Evidence" target:self action:@selector(readControlEvidence:)];
    self.evidenceShare = [self shareMenu:@"evidence"];
    self.evidenceSummary = Note(@"");
    self.evidenceRows = Stack(NSUserInterfaceLayoutOrientationVertical, 8, @[]);
    self.renderedEvidence = nil;
    NSStackView *panel = Stack(NSUserInterfaceLayoutOrientationVertical, 12, @[]);
    FullWidth(panel, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        Label(@"Main Body read checks", 16, NSFontWeightSemibold, NSColor.labelColor),
        Spacer(), self.evidenceShare, self.evidenceRead
    ]));
    FullWidth(panel, self.evidenceSummary);
    FullWidth(panel, self.evidenceRows);
    return AtTop(Card(panel));
}

- (void)updateTundraEvidence:(BOOL)connected busy:(BOOL)busy {
    NSArray *evidence = Items(self.state[@"Evidence"]);
    self.evidenceRead.enabled = connected && !busy;
    self.evidenceRead.title = evidence.count ? @"Read Again" : @"Read Evidence";
    self.evidenceShare.enabled = [self savedFile:@"evidence"] && !busy;
    NSString *previous = String(self.state[@"EvidencePreviousTime"]);
    NSString *hint;
    if (busy) {
        hint = @"Waiting for Main Body replies…";
    } else if (previous.length) {
        NSInteger changes = [self.state[@"EvidenceChanges"] integerValue];
        hint = [NSString stringWithFormat:@"%ld %@ compared with %@.", (long)changes,
            changes == 1 ? @"difference" : @"differences", DisplayTime(previous)];
    } else if (evidence.count) {
        hint = @"Move one switch by hand, then read again to compare.";
    } else {
        hint = connected ? @"Ready to read with the truck awake."
            : @"Connect a WiCAN Pro v6 with the truck awake to read five Main Body records and compare them with the last read.";
    }
    if ([hint isEqualToString:self.evidenceHint] && [evidence isEqualToArray:self.renderedEvidence]) return;
    self.evidenceHint = hint;
    self.evidenceSummary.stringValue = hint;
    self.renderedEvidence = evidence;
    ClearRows(self.evidenceRows);
    for (NSDictionary *row in evidence) {
        NSStackView *item = Stack(NSUserInterfaceLayoutOrientationVertical, 2, @[]);
        FullWidth(item, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
            Label(String(row[@"Name"]), 13, NSFontWeightMedium, NSColor.labelColor), Spacer(),
            Chip(String(row[@"Status"]))
        ]));
        NSTextField *detail = Note(String(row[@"Detail"]));
        detail.maximumNumberOfLines = 2;
        FullWidth(item, detail);
        NSString *change = String(row[@"Change"]);
        if (change.length) FullWidth(item, Note(change));
        FullWidth(self.evidenceRows, item);
    }
}

- (NSView *)tundraSignalMap {
    self.signalMapRead = [NSButton buttonWithTitle:@"Read All" target:self action:@selector(readSignalMap:)];
    self.signalMapShare = [self shareMenu:@"signal-map"];
    self.signalMapChangedOnly = [NSButton checkboxWithTitle:@"Changes only" target:self action:@selector(signalMapFilterChanged:)];
    self.signalMapSummary = Note(@"");
    self.signalMapFilter = [NSSearchField new];
    self.signalMapFilter.placeholderString = @"Filter records";
    self.signalMapFilter.accessibilityLabel = @"Filter Signal Map records";
    self.signalMapFilter.target = self;
    self.signalMapFilter.action = @selector(signalMapFilterChanged:);
    [self.signalMapFilter.widthAnchor constraintEqualToConstant:210].active = YES;
    self.signalMapScroll = Scroller();
    self.renderedSignalMap = nil;
    self.signalMapHint = nil;
    NSStackView *body = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(body, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        Label(@"Main Body and engine records", 16, NSFontWeightSemibold, NSColor.labelColor),
        Spacer(), self.signalMapFilter, self.signalMapChangedOnly, self.signalMapShare, self.signalMapRead
    ]));
    FullWidth(body, self.signalMapSummary);
    self.recordInspector = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    self.inspectorCard = Card(self.recordInspector);
    [self.inspectorCard.widthAnchor constraintEqualToConstant:290].active = YES;
    self.inspectorCard.hidden = !self.selectedRecord;
    NSStackView *split = Stack(NSUserInterfaceLayoutOrientationHorizontal, 14, @[self.signalMapScroll, self.inspectorCard]);
    split.alignment = NSLayoutAttributeTop;
    [self.signalMapScroll.heightAnchor constraintEqualToAnchor:split.heightAnchor].active = YES;
    [split setHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationVertical];
    [split setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationVertical];
    FullWidth(body, split);
    NSView *view = [NSView new];
    Fill(view, body, 0, 0);
    return view;
}

- (void)updateTundraSignalMap:(BOOL)available busy:(BOOL)busy {
    [self loadReferenceData];
    NSArray *rows = Items(self.state[@"SignalMap"]);
    BOOL read = rows.count > 0;
    if (!read) {
        // Before the first read, list the records that will be read so the filter and search links have something to show.
        NSMutableArray *known = [NSMutableArray arrayWithCapacity:self.signalEntries.count];
        for (NSDictionary *entry in self.signalEntries) {
            [known addObject:@{@"Module": String(entry[@"ecu"]), @"Evidence": String(entry[@"status"]),
                               @"Name": [NSString stringWithFormat:@"%@ · %@", String(entry[@"id"]), String(entry[@"name"])]}];
        }
        rows = known;
    }
    NSString *readTime = String(self.state[@"SignalMapTime"]);
    if (read && ![readTime isEqualToString:self.historyTime]) {
        // Keep each record's value from every read this session, newest last.
        self.historyTime = readTime;
        NSRange clock = [readTime rangeOfString:@"T"];
        NSString *when = clock.location != NSNotFound && readTime.length >= clock.location + 9 ? [readTime substringWithRange:NSMakeRange(clock.location + 1, 8)] : readTime;
        for (NSDictionary *row in rows) {
            NSString *key = RecordKey(String(row[@"Module"]), [String(row[@"Name"]) componentsSeparatedByString:@" · "].firstObject);
            NSString *status = String(row[@"Status"]);
            NSMutableArray *history = self.signalHistory[key] ?: (self.signalHistory[key] = [NSMutableArray new]);
            [history addObject:@[when, [status isEqualToString:@"READ OK"] ? String(row[@"Detail"]) : status]];
            if (history.count > 10) [history removeObjectAtIndex:0];
        }
    }
    BOOL changedOnly = self.signalMapChangedOnly.state == NSControlStateValueOn;
    NSString *filter = Trimmed(self.signalMapFilter.stringValue);
    self.signalMapRead.enabled = available && !busy;
    self.signalMapRead.title = read ? @"Read Again" : @"Read All";
    self.signalMapShare.enabled = [self savedFile:@"signal-map"] && !busy;
    NSString *previous = String(self.state[@"SignalMapPreviousTime"]);
    NSString *hint;
    if (busy) {
        hint = @"Reading Main Body and engine records. A full pass takes about 30 seconds.";
    } else if (previous.length) {
        NSInteger changes = [self.state[@"SignalMapChanges"] integerValue];
        hint = [NSString stringWithFormat:@"%ld %@ compared with %@.", (long)changes,
            changes == 1 ? @"difference" : @"differences", DisplayTime(previous)];
    } else if (read) {
        hint = @"VERIFIED readings are confirmed on this truck. PROBE readings are being checked. Other rows answered, and their meaning is not confirmed yet. Change one thing on the truck, then read again.";
    } else {
        hint = available ? @"Reads every Data List record that answered on this truck, with service 0x22 only."
            : @"Connect a WiCAN Pro v6 with the truck awake, or use Try Demo.";
    }
    NSString *key = [NSString stringWithFormat:@"%@|%@|%@", hint, changedOnly ? @"changes" : @"all", filter];
    if ([key isEqualToString:self.signalMapHint] && [rows isEqualToArray:self.renderedSignalMap]) return;
    self.signalMapHint = key;
    self.signalMapSummary.stringValue = hint;
    self.renderedSignalMap = rows;
    NSStackView *list = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    self.signalRowViews = [NSMutableDictionary new];
    NSUInteger shown = 0;
    NSString *module = nil;
    for (NSDictionary *row in rows) {
        NSString *change = String(row[@"Change"]), *status = String(row[@"Status"]);
        if (changedOnly && !change.length) continue;
        if (filter.length && !Matches([NSString stringWithFormat:@"%@ %@ %@", String(row[@"Module"]), String(row[@"Name"]), String(row[@"Evidence"])], filter)) continue;
        if (![String(row[@"Module"]) isEqualToString:module]) {
            module = String(row[@"Module"]);
            // Each module heading doubles as the column header for its rows.
            NSStackView *header = Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[
                Label(module, 14, NSFontWeightSemibold, NSColor.labelColor), Spacer(),
                Label(@"Value", 11, NSFontWeightSemibold, NSColor.secondaryLabelColor), HeaderCell(@"Evidence", 82), ChipCell(@"", 20)
            ]);
            header.edgeInsets = NSEdgeInsetsMake(0, 6, 0, 6);
            if (list.arrangedSubviews.count) [list setCustomSpacing:16 afterView:list.arrangedSubviews.lastObject];
            FullWidth(list, header);
            [list setCustomSpacing:4 afterView:header];
        }
        NSTextField *name = Label(String(row[@"Name"]), 13, NSFontWeightRegular, NSColor.labelColor);
        name.lineBreakMode = NSLineBreakByTruncatingTail;
        name.toolTip = name.stringValue;
        [name setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
        NSView *value = status.length ? Chip(status) : Label(@"Not read", 12, NSFontWeightRegular, NSColor.tertiaryLabelColor);
        if ([status isEqualToString:@"READ OK"]) {
            NSTextField *bytes = Label(String(row[@"Detail"]), 12, NSFontWeightRegular, NSColor.labelColor);
            bytes.font = [NSFont monospacedSystemFontOfSize:12 weight:NSFontWeightRegular];
            bytes.lineBreakMode = NSLineBreakByTruncatingTail;
            bytes.toolTip = bytes.stringValue;
            // Long records reach 32 bytes; truncate them rather than widen the window, but after the name.
            [bytes setContentCompressionResistancePriority:NSLayoutPriorityWindowSizeStayPut - 1 forOrientation:NSLayoutConstraintOrientationHorizontal];
            value = bytes;
        }
        NSString *key = RecordKey(String(row[@"Module"]), [String(row[@"Name"]) componentsSeparatedByString:@" · "].firstObject);
        NSButton *details = [NSButton buttonWithImage:[NSImage imageWithSystemSymbolName:@"info.circle" accessibilityDescription:nil]
            target:self action:@selector(selectRecord:)];
        details.bordered = NO;
        details.identifier = key;
        details.accessibilityLabel = [@"Show details for " stringByAppendingString:name.stringValue];
        [details.widthAnchor constraintEqualToConstant:20].active = YES;
        NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[name, Spacer(), value, EvidenceCell(String(row[@"Evidence"])), details]);
        [line.heightAnchor constraintEqualToConstant:24].active = YES;
        NSStackView *item = Stack(NSUserInterfaceLayoutOrientationVertical, 2, @[]);
        item.edgeInsets = NSEdgeInsetsMake(0, 6, 0, 6);
        item.identifier = key;
        [item addGestureRecognizer:[[NSClickGestureRecognizer alloc] initWithTarget:self action:@selector(selectRecord:)]];
        self.signalRowViews[key] = item;
        Highlight(item, [key isEqualToString:self.selectedRecord]);
        FullWidth(item, line);
        if (change.length) {
            NSTextField *note = Note(change);
            note.textColor = NSColor.systemOrangeColor;
            FullWidth(item, note);
        }
        FullWidth(list, item);
        shown++;
    }
    if (!shown && rows.count) FullWidth(list, Card(Note(filter.length ? @"No records match the filter." : @"No changes in this read.")));
    [self.host layoutSubtreeIfNeeded];
    SetDocument(self.signalMapScroll, list);
    if (self.selectedRecord) [self showRecord:self.selectedRecord];
}

- (void)selectRecord:(id)sender {
    NSView *view = [sender isKindOfClass:NSGestureRecognizer.class] ? [sender view] : sender;
    [self showRecord:view.identifier];
}

- (void)closeRecord:(id)sender { [self showRecord:nil]; }

// Fills the Signal Map inspector for "Module|0x1234", or hides it for nil.
- (void)showRecord:(NSString *)key {
    if (self.selectedRecord) Highlight(self.signalRowViews[self.selectedRecord], NO);
    NSDictionary *entry = key ? self.signalsByKey[key] : nil;
    self.selectedRecord = entry ? key : nil;
    self.inspectorCard.hidden = !entry;
    ClearRows(self.recordInspector);
    if (!entry) return;
    Highlight(self.signalRowViews[key], YES);
    NSString *module = String(entry[@"ecu"]), *identifier = String(entry[@"id"]);
    NSDictionary *reading = nil;
    for (NSDictionary *row in Items(self.state[@"SignalMap"])) {
        if ([String(row[@"Module"]) isEqualToString:module] && [String(row[@"Name"]) hasPrefix:[identifier stringByAppendingString:@" · "]]) reading = row;
    }
    NSButton *close = [NSButton buttonWithImage:[NSImage imageWithSystemSymbolName:@"xmark" accessibilityDescription:nil] target:self action:@selector(closeRecord:)];
    close.bordered = NO;
    close.accessibilityLabel = @"Close record details";
    NSTextField *where = Label([NSString stringWithFormat:@"%@  ·  %@", module, identifier], 11, NSFontWeightMedium, NSColor.secondaryLabelColor);
    where.font = [NSFont monospacedSystemFontOfSize:11 weight:NSFontWeightMedium];
    FullWidth(self.recordInspector, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[where, Spacer(), close]));
    NSTextField *title = Note(String(entry[@"name"]));
    title.font = [NSFont systemFontOfSize:15 weight:NSFontWeightSemibold];
    title.textColor = NSColor.labelColor;
    FullWidth(self.recordInspector, title);
    [self.recordInspector addArrangedSubview:Chip(String(entry[@"status"]))];

    void (^section)(NSString *, NSArray<NSString *> *, BOOL) = ^(NSString *caption, NSArray<NSString *> *lines, BOOL mono) {
        NSTextField *heading = Label(caption.uppercaseString, 10, NSFontWeightSemibold, NSColor.secondaryLabelColor);
        [self.recordInspector setCustomSpacing:14 afterView:self.recordInspector.arrangedSubviews.lastObject];
        [self.recordInspector addArrangedSubview:heading];
        [self.recordInspector setCustomSpacing:4 afterView:heading];
        for (NSString *text in lines) {
            NSTextField *line = Note(text);
            line.textColor = NSColor.labelColor;
            if (mono) line.font = [NSFont monospacedSystemFontOfSize:12 weight:NSFontWeightRegular];
            FullWidth(self.recordInspector, line);
        }
    };
    NSString *status = String(reading[@"Status"]);
    section(@"Current value", @[!reading ? @"Not read yet" : [status isEqualToString:@"READ OK"] ? String(reading[@"Detail"]) : status], YES);
    NSDictionary *states = Fields(entry[@"states"]);
    NSString *sample = String(entry[@"sample"]);
    NSString *sampleState = String(states[sample]);
    section(@"Captured on the truck", @[sampleState.length ? [NSString stringWithFormat:@"%@ · %@", sampleState, sample] : sample], YES);
    NSMutableArray *labels = [NSMutableArray new];
    for (NSString *raw in [states.allKeys sortedArrayUsingSelector:@selector(compare:)]) [labels addObject:[NSString stringWithFormat:@"%@   %@", raw, states[raw]]];
    if (labels.count) section(@"Decoded states", labels, YES);
    else section(@"Decoded states", @[@"None confirmed. Change one thing on the truck and read again to learn what this record means."], NO);
    NSString *entity = String(entry[@"entity"]);
    if (entity.length) section(@"Home Assistant (WiCAN parameter)", @[entity], YES);
    NSMutableArray *history = [NSMutableArray new];
    for (NSArray *point in [self.signalHistory[key] reverseObjectEnumerator]) [history addObject:[NSString stringWithFormat:@"%@   %@", point[0], point[1]]];
    section(@"This session", history.count ? history : @[@"Read All to start a history."], history.count > 0);
    NSString *catalogTitle = self.catalogTitles[key];
    if (catalogTitle) {
        LinkButton *open = [LinkButton buttonWithTitle:@"Open in Catalog" target:self action:@selector(openLink:)];
        open.destination = @{@"row": @([self rowForTitle:@"Catalog"]), @"filter": catalogTitle};
        open.toolTip = catalogTitle;
        [self.recordInspector setCustomSpacing:14 afterView:self.recordInspector.arrangedSubviews.lastObject];
        [self.recordInspector addArrangedSubview:open];
    }
}

- (void)loadModuleCatalog {
    if (!self.modulesByCategory) {
        char *json = macstream_modules();
        NSDictionary *catalog = [NSJSONSerialization JSONObjectWithData:[NSData dataWithBytesNoCopy:json length:strlen(json) freeWhenDone:YES]
                                                                options:0 error:NULL];
        NSMutableDictionary *modules = [NSMutableDictionary new];
        for (NSDictionary *module in Items(catalog[@"modules"])) modules[module[@"category"]] = module;
        self.modulesByCategory = modules;
        self.moduleProfiles = Items(catalog[@"profiles"]);
    }
}

- (void)fillCatalogModules {
    [self.catalogModule removeAllItems];
    [self.catalogModule addItemWithTitle:@"All modules"];
    NSDictionary *profile = self.catalogProfile.selectedItem.representedObject;
    NSArray *modules = [self.modulesByCategory.allValues sortedArrayUsingDescriptors:@[
        [NSSortDescriptor sortDescriptorWithKey:@"name" ascending:YES selector:@selector(localizedStandardCompare:)]
    ]];
    for (NSDictionary *module in modules) {
        if (profile && ![profile[@"modules"] containsObject:module[@"category"]]) continue;
        [self.catalogModule addItemWithTitle:module[@"name"]];
        self.catalogModule.lastItem.representedObject = module[@"category"];
    }
}

- (NSView *)tundraCatalog {
    [self loadReferenceData];
    [self loadModuleCatalog];
    self.catalogKind = [NSPopUpButton new];
    self.catalogKind.accessibilityLabel = @"Catalog section";
    [self.catalogKind addItemsWithTitles:@[@"Fields", @"Customize", @"Active Tests", @"Highlights"]];
    self.catalogProfile = [NSPopUpButton new];
    self.catalogProfile.accessibilityLabel = @"Catalog profile";
    [self.catalogProfile addItemWithTitle:@"All profiles"];
    for (NSDictionary *profile in self.moduleProfiles) {
        [self.catalogProfile addItemWithTitle:[NSString stringWithFormat:@"%@ · %@", profile[@"name"], profile[@"id"]]];
        self.catalogProfile.lastItem.representedObject = profile;
    }
    self.catalogModule = [NSPopUpButton new];
    self.catalogModule.accessibilityLabel = @"Catalog module";
    [self fillCatalogModules];
    for (NSPopUpButton *menu in @[self.catalogKind, self.catalogProfile, self.catalogModule]) {
        menu.target = self;
        menu.action = @selector(catalogFilterChanged:);
    }
    [self.catalogModule setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    self.catalogSearch = [NSSearchField new];
    self.catalogSearch.placeholderString = @"Search names, groups or IDs";
    self.catalogSearch.accessibilityLabel = @"Search diagnostic catalog";
    self.catalogSearch.delegate = self;
    self.catalogCount = Label(@"", 12, NSFontWeightMedium, NSColor.secondaryLabelColor);
    self.catalogPrevious = [NSButton buttonWithTitle:@"Previous" target:self action:@selector(showCatalogPage:)];
    self.catalogNext = [NSButton buttonWithTitle:@"Next" target:self action:@selector(showCatalogPage:)];
    self.catalogScroll = Scroller();
    NSStackView *body = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(body, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[self.catalogKind, self.catalogProfile, self.catalogModule]));
    FullWidth(body, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[self.catalogSearch, self.catalogCount, self.catalogPrevious, self.catalogNext]));
    FullWidth(body, Note(@"Reference only. Catalog entries do not confirm installed equipment or enable vehicle commands."));
    FullWidth(body, self.catalogScroll);
    NSView *view = [NSView new];
    Fill(view, body, 0, 0);
    return view;
}

- (void)catalogFilterChanged:(id)sender {
    if (sender == self.catalogProfile) [self fillCatalogModules];
    [self filterTundraCatalog];
}

- (void)filterTundraCatalog { [self showCatalogPage:nil]; }

- (void)showCatalogPage:(NSButton *)sender {
    NSString *kind = self.catalogKind.titleOfSelectedItem;
    BOOL highlights = [kind isEqual:@"Highlights"];
    self.catalogModule.hidden = self.catalogProfile.hidden = highlights;
    self.catalogPrevious.hidden = self.catalogNext.hidden = highlights;
    if (highlights) {
        [self showCatalogHighlights];
        return;
    }
    int offset = (int)sender.tag;
    NSDictionary *page = CatalogPage(Trimmed(self.catalogSearch.stringValue), kind, @"",
        [self.catalogProfile.selectedItem.representedObject[@"id"] intValue], [self.catalogModule.selectedItem.representedObject intValue], offset);
    NSArray *entries = Items(page[@"Rows"]);
    int total = [page[@"Total"] intValue], end = offset + (int)entries.count;
    self.catalogPrevious.enabled = offset > 0;
    self.catalogPrevious.tag = [page[@"Previous"] integerValue];
    self.catalogNext.enabled = end < total;
    self.catalogNext.tag = end;
    self.catalogCount.stringValue = total ? [NSString stringWithFormat:@"%d–%d of %d", offset + 1, end, total] : @"No matches";
    NSStackView *rows = Stack(NSUserInterfaceLayoutOrientationVertical, 5, @[]);
    for (NSDictionary *entry in entries) {
        NSStackView *labels = Stack(NSUserInterfaceLayoutOrientationVertical, 2, @[]);
        NSTextField *title = Note(entry[@"Title"]);
        title.textColor = NSColor.labelColor;
        title.font = [NSFont systemFontOfSize:13 weight:NSFontWeightMedium];
        FullWidth(labels, title);
        FullWidth(labels, Note(entry[@"Detail"]));
        FullWidth(rows, Card(labels));
    }
    if (!entries.count) FullWidth(rows, Card(Note(@"Try a different section, profile, module or search term.")));
    [self.host layoutSubtreeIfNeeded];
    SetDocument(self.catalogScroll, rows);
    [self.catalogScroll.documentView scrollPoint:NSZeroPoint];
}

- (void)showCatalogHighlights {
    NSStackView *rows = Stack(NSUserInterfaceLayoutOrientationVertical, 5, @[]);
    NSArray<NSString *> *priorities = @[@"USB baseline", @"Validate first", @"Comfort and diagnostics", @"Further investigation"];
    NSString *query = Trimmed(self.catalogSearch.stringValue);
    NSInteger lastPriority = -1;
    NSUInteger count = 0;
    for (NSDictionary *entry in self.catalogEntries) {
        NSString *title = String(entry[@"title"]), *system = String(entry[@"system"]), *kind = String(entry[@"kind"]);
        NSString *identifier = String(entry[@"id"]), *status = String(entry[@"status"]);
        NSString *detail = [NSString stringWithFormat:@"%@  ·  %@  ·  %@", system, kind, identifier];
        NSString *search = [NSString stringWithFormat:@"%@ %@ %@", title, detail, status];
        if (!Matches(search, query)) continue;
        NSInteger priority = [entry[@"priority"] integerValue];
        if (priority != lastPriority && priority >= 0 && priority < (NSInteger)priorities.count) {
            [rows addArrangedSubview:Label(priorities[priority], 14, NSFontWeightSemibold, NSColor.labelColor)];
            lastPriority = priority;
        }
        NSTextField *name = Note(title);
        name.textColor = NSColor.labelColor;
        name.font = [NSFont systemFontOfSize:13 weight:NSFontWeightMedium];
        NSStackView *labels = Stack(NSUserInterfaceLayoutOrientationVertical, 2, @[]);
        FullWidth(labels, name);
        FullWidth(labels, Note(detail));
        [labels setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
        NSView *link = ChipCell(@"", 20);
        NSNumber *setting = self.settingIndexes[identifier];
        if (self.signalsByKey[RecordKey(system, identifier)]) {
            link = [self link:@"point.3.connected.trianglepath.dotted" label:[NSString stringWithFormat:@"Open %@ in Signal Map", identifier]
                           to:@{@"row": @([self rowForTitle:@"Signal Map"]), @"filter": [NSString stringWithFormat:@"%@ %@", system, identifier],
                                @"record": RecordKey(system, identifier)}];
        } else if (setting) {
            link = [self link:@"slider.horizontal.3" label:[@"Open in Customize: " stringByAppendingString:title]
                           to:@{@"row": @([self rowForTitle:@"Customize"]), @"select": setting}];
        }
        FullWidth(rows, Card(Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[labels, Spacer(), ChipCell(status, 104), link])));
        count++;
    }
    if (!count) FullWidth(rows, Card(Note(@"No matches. Try a system name, operation, or ID.")));
    self.catalogCount.stringValue = [NSString stringWithFormat:@"%lu of %lu", (unsigned long)count, (unsigned long)self.catalogEntries.count];
    [self.host layoutSubtreeIfNeeded];
    SetDocument(self.catalogScroll, rows);
}

#pragma mark Modules

// Groups and members carry their profiles only when they apply to some of the three Tundra profiles.
static BOOL InProfile(id profiles, NSNumber *profile) {
    return ![profiles isKindOfClass:NSArray.class] || [profiles containsObject:profile];
}

- (NSTableView *)moduleListTable:(NSString *)label {
    NSTableView *table = [NSTableView new];
    table.style = NSTableViewStyleSourceList;
    table.headerView = nil;
    table.backgroundColor = NSColor.clearColor;
    table.rowHeight = 36;
    table.columnAutoresizingStyle = NSTableViewFirstColumnOnlyAutoresizingStyle;
    [table addTableColumn:[[NSTableColumn alloc] initWithIdentifier:label]];
    table.dataSource = self;
    table.delegate = self;
    table.accessibilityLabel = label;
    return table;
}

- (NSView *)tundraModules {
    [self loadReferenceData];
    [self loadModuleCatalog];
    self.moduleProfile = [NSPopUpButton new];
    self.moduleProfile.accessibilityLabel = @"Techstream vehicle profile";
    // The owner's truck answered with a forward radar and no hybrid module on 2026-12-04, which is the RADAR CRUISE profile.
    NSString *stored = [NSUserDefaults.standardUserDefaults stringForKey:@"ModuleProfile"] ?: @"12479";
    for (NSDictionary *profile in self.moduleProfiles) {
        [self.moduleProfile addItemWithTitle:[NSString stringWithFormat:@"%@ · %@", profile[@"name"], profile[@"id"]]];
        self.moduleProfile.lastItem.representedObject = profile;
        if ([[profile[@"id"] stringValue] isEqualToString:stored]) [self.moduleProfile selectItem:self.moduleProfile.lastItem];
    }
    self.moduleProfile.target = self;
    self.moduleProfile.action = @selector(showModules);
    self.moduleGroup = [NSPopUpButton new];
    self.moduleGroup.accessibilityLabel = @"Data List";
    self.moduleGroup.target = self;
    self.moduleGroup.action = @selector(showReadings);
    self.readingFilter = [NSSearchField new];
    self.readingFilter.placeholderString = @"Filter readings";
    self.readingFilter.accessibilityLabel = @"Filter readings";
    self.readingFilter.target = self;
    self.readingFilter.action = @selector(showReadings);
    [self.readingFilter.widthAnchor constraintEqualToConstant:210].active = YES;
    self.readingCount = Label(@"", 12, NSFontWeightMedium, NSColor.secondaryLabelColor);
    self.moduleInfo = Note(@"");
    self.moduleReadButton = [NSButton buttonWithTitle:@"Read" target:self action:@selector(readModule:)];
    self.moduleChangeButton = [NSButton buttonWithTitle:@"Change Setting…" target:self action:@selector(changeModuleSetting:)];
    self.moduleChangeButton.toolTip = @"In a Customize list, change the selected setting on the truck after reading it.";
    self.moduleReadHint = Note(@"");
    self.renderedModuleRead = nil;

    self.moduleTable = [self moduleListTable:@"Modules"];
    self.moduleTable.allowsEmptySelection = NO;
    self.moduleTable.floatsGroupRows = NO;
    self.readingTable = [self moduleListTable:@"Readings"];
    self.readingTable.target = self;
    self.readingTable.doubleAction = @selector(openReading:);
    NSScrollView *modules = [NSScrollView new], *readings = [NSScrollView new];
    modules.documentView = self.moduleTable;
    readings.documentView = self.readingTable;
    modules.drawsBackground = readings.drawsBackground = NO;
    modules.hasVerticalScroller = readings.hasVerticalScroller = YES;
    NSView *moduleCard = Card(modules), *readingCard = Card(readings);
    [moduleCard.widthAnchor constraintEqualToConstant:290].active = YES;
    NSStackView *split = Stack(NSUserInterfaceLayoutOrientationHorizontal, 14, @[moduleCard, readingCard]);
    split.alignment = NSLayoutAttributeTop;
    [moduleCard.heightAnchor constraintEqualToAnchor:split.heightAnchor].active = YES;
    [readingCard.heightAnchor constraintEqualToAnchor:split.heightAnchor].active = YES;
    [split setHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationVertical];
    [split setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationVertical];

    NSStackView *body = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(body, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        self.moduleProfile, self.moduleGroup, Spacer(), self.readingCount, self.readingFilter, self.moduleChangeButton, self.moduleReadButton
    ]));
    FullWidth(body, self.moduleInfo);
    FullWidth(body, self.moduleReadHint);
    FullWidth(body, split);
    NSView *view = [NSView new];
    Fill(view, body, 0, 0);
    [self showModules];
    return view;
}

// Lists the selected profile's ECU menu under its Powertrain, Chassis and Body headings, keeping the selected module.
- (void)showModules {
    NSDictionary *profile = self.moduleProfile.selectedItem.representedObject;
    [NSUserDefaults.standardUserDefaults setObject:[profile[@"id"] stringValue] forKey:@"ModuleProfile"];
    NSMutableArray *rows = [NSMutableArray new];
    NSString *area = nil;
    NSInteger selected = -1;
    for (NSNumber *category in Items(profile[@"modules"])) {
        NSDictionary *module = self.modulesByCategory[category];
        if (![module[@"area"] isEqual:area]) [rows addObject:@{@"group": (area = String(module[@"area"]))}];
        NSUInteger lists = 1;
        for (NSDictionary *group in Items(module[@"groups"])) lists += InProfile(group[@"profiles"], profile[@"id"]);
        if ([category isEqual:self.moduleCategory] || (selected < 0 && !self.moduleCategory)) selected = rows.count;
        [rows addObject:@{@"title": String(module[@"name"]), @"category": category,
                          @"subtitle": [NSString stringWithFormat:@"%lu field rows · %lu %@", (unsigned long)Items(module[@"fields"]).count,
                                        (unsigned long)lists, lists == 1 ? @"list" : @"lists"]}];
    }
    if (selected < 0) selected = 1;  // the module isn't in this profile's menu: take the first one under the first heading
    self.moduleRows = rows;
    self.moduleCategory = rows[selected][@"category"];
    [self.moduleTable reloadData];
    [self.moduleTable selectRowIndexes:[NSIndexSet indexSetWithIndex:selected] byExtendingSelection:NO];
    // Scrolling before the table is on screen leaves it a few points down, under its first heading.
    if (self.moduleTable.window) {
        [self.moduleTable scrollRowToVisible:selected];
        [self.moduleTable scrollRowToVisible:selected - 1];  // the heading or module above, so the first module keeps its heading
    }
    [self showModuleGroups];
}

// Offers All Data and the module's packaged lists for this profile, keeping the list name when the new module has it.
- (void)showModuleGroups {
    NSDictionary *module = self.modulesByCategory[self.moduleCategory];
    NSNumber *profile = self.moduleProfile.selectedItem.representedObject[@"id"];
    NSString *previous = self.moduleGroup.titleOfSelectedItem;
    [self.moduleGroup removeAllItems];
    [self.moduleGroup addItemWithTitle:@"All Data"];
    for (NSDictionary *group in Items(module[@"groups"])) {
        if (!InProfile(group[@"profiles"], profile) || [self.moduleGroup itemWithTitle:String(group[@"name"])]) continue;
        [self.moduleGroup addItemWithTitle:String(group[@"name"])];
        self.moduleGroup.lastItem.representedObject = group;
    }
    if (previous && [self.moduleGroup itemWithTitle:previous]) [self.moduleGroup selectItemWithTitle:previous];
    self.moduleInfo.stringValue = [NSString stringWithFormat:@"%@ · category %@ · %@. %@", module[@"area"], module[@"category"],
                                   module[@"file"], String(module[@"description"])];
    [self showReadings];
}

- (void)showReadings {
    [self fillReadings];
    [self.readingTable scrollRowToVisible:0];
    [self updateModuleRead];
}

// All Data lists the module's catalog fields in order, minus Techstream's All Data exclusions; a named list keeps
// its packaged positions, including two readings at one position. Values come from the last read of this module.
- (void)fillReadings {
    NSDictionary *module = self.modulesByCategory[self.moduleCategory];
    NSDictionary *read = self.state[@"ModuleRead"];
    NSMutableDictionary *values = [NSMutableDictionary new];
    if ([read[@"Category"] isEqual:self.moduleCategory]) {
        for (NSDictionary *row in Items(read[@"Rows"])) {
            values[row[@"Field"]] = [row[@"Status"] isEqual:@"READ OK"] ? String(row[@"Value"]) : String(row[@"Status"]);
        }
    }
    NSArray *fields = Items(module[@"fields"]);
    NSDictionary *group = self.moduleGroup.selectedItem.representedObject;
    NSNumber *profile = self.moduleProfile.selectedItem.representedObject[@"id"];
    NSString *query = Trimmed(self.readingFilter.stringValue);
    NSMutableArray *rows = [NSMutableArray new];
    __block NSUInteger total = 0;
    void (^add)(NSInteger, NSInteger) = ^(NSInteger position, NSInteger index) {
        total++;
        NSDictionary *field = fields[index];
        NSString *did = String(field[@"did"]);
        NSMutableArray *labels = [NSMutableArray new];
        for (NSArray *state in Items(field[@"states"])) [labels addObject:String(state.lastObject)];
        NSMutableArray *facts = [NSMutableArray new];
        for (NSString *fact in @[did, String(field[@"unit"]), [labels componentsJoinedByString:@" / "], String(field[@"help"])]) if (fact.length) [facts addObject:fact];
        NSString *record = did.length ? RecordKey(String(module[@"name"]), did) : nil;
        NSDictionary *signal = record ? self.signalsByKey[record] : nil;
        if (signal) [facts addObject:[@"Answered on this truck · " stringByAppendingString:String(signal[@"status"])]];
        NSString *title = [NSString stringWithFormat:@"%ld  %@", (long)position, String(field[@"label"])];
        NSString *baseline = [self.moduleCategory isEqual:@449] ? String(Fields(self.state[@"LightingBaseline"])[@(index).stringValue]) : @"";
        if (baseline.length) [facts insertObject:[@"Connection baseline: " stringByAppendingString:baseline] atIndex:0];
        NSString *value = values[@(index)];
        if (value.length) title = [NSString stringWithFormat:@"%@  —  %@", title, value];
        NSString *subtitle = facts.count ? [facts componentsJoinedByString:@" · "] : @"No data identifier in the catalog";
        if (!Matches([NSString stringWithFormat:@"%@ %@", title, subtitle], query)) return;
        NSMutableDictionary *row = [@{@"title": title, @"subtitle": subtitle, @"field": @(index)} mutableCopy];
        if (did.length) row[@"did"] = did;
        if (signal) row[@"record"] = record;
        [rows addObject:row];
    };
    if (group) {
        for (NSDictionary *member in Items(group[@"members"])) {
            NSInteger index = [member[@"f"] integerValue];
            if (InProfile(member[@"p"], profile) && index < (NSInteger)fields.count) add([member[@"n"] integerValue], index);
        }
    } else {
        NSInteger position = 0;
        for (NSUInteger index = 0; index < fields.count; index++) if (![fields[index][@"allData"] isEqual:@NO]) add(++position, index);
    }
    self.readingRows = rows;
    [self.readingTable reloadData];
    self.readingCount.stringValue = query.length ? [NSString stringWithFormat:@"%lu of %lu", (unsigned long)rows.count, (unsigned long)total]
                                                 : [NSString stringWithFormat:@"%lu %@", (unsigned long)total, total == 1 ? @"reading" : @"readings"];
}

// The modules MacStream has an address for on the truck, from Go's readableModules.
static BOOL ModuleReadable(NSDictionary *module) {
    static NSArray *names;
    if (!names) names = JSONItems(macstream_readable_modules());
    return [names containsObject:String(module[@"name"])];
}

- (NSUInteger)listedIdentifiers {
    NSMutableSet *identifiers = [NSMutableSet new];
    for (NSDictionary *row in self.readingRows) if (row[@"did"]) [identifiers addObject:row[@"did"]];
    return identifiers.count;
}

// Reads the identifiers behind the listed readings, so a filter or a named list keeps the read short.
- (void)readModule:(id)sender {
    NSMutableArray *fields = [NSMutableArray new];
    for (NSDictionary *row in self.readingRows) if (row[@"did"]) [fields addObject:[row[@"field"] stringValue]];
    if (!fields.count) return;
    macstream_action("read-module", (char *)self.moduleCategory.stringValue.UTF8String,
                     (char *)[fields componentsJoinedByString:@","].UTF8String, "", "");
}

// The selected reading when it is a Customize setting this module's last read returned: its field, labels and value.
- (NSDictionary *)changeableSetting {
    if (![self.moduleGroup.titleOfSelectedItem hasPrefix:@"Customize: "]) return nil;
    NSInteger selected = self.readingTable.selectedRow;
    NSDictionary *read = self.state[@"ModuleRead"];
    if (selected < 0 || selected >= (NSInteger)self.readingRows.count || ![read[@"Category"] isEqual:self.moduleCategory]) return nil;
    NSNumber *index = self.readingRows[selected][@"field"];
    NSDictionary *field = Items(self.modulesByCategory[self.moduleCategory][@"fields"])[index.integerValue];
    if ([field[@"kind"] integerValue] != 1 || Items(field[@"states"]).count < 2) return nil;
    for (NSDictionary *row in Items(read[@"Rows"])) {
        if ([row[@"Field"] isEqual:index] && [row[@"Status"] isEqual:@"READ OK"]) {
            for (NSArray *state in Items(field[@"states"])) {
                if ([state.lastObject isEqual:row[@"Value"]])
                    return @{@"field": index, @"label": String(field[@"label"]), @"states": Items(field[@"states"]), @"value": row[@"Value"]};
            }
        }
    }
    return nil;
}

// Confirms a new choice for the selected Customize setting; Go reads the record, changes only that setting and reads it back.
- (void)changeModuleSetting:(id)sender {
    NSDictionary *setting = [self changeableSetting];
    if (!setting || self.window.attachedSheet) return;
    NSPopUpButton *choice = [[NSPopUpButton alloc] initWithFrame:NSMakeRect(0, 0, 260, 26)];
    choice.accessibilityLabel = @"New setting value";
    for (NSArray *state in setting[@"states"]) {
        [choice addItemWithTitle:String(state.lastObject)];
        choice.lastItem.representedObject = state.firstObject;
        if ([String(state.lastObject) isEqualToString:setting[@"value"]]) [choice selectItem:choice.lastItem];
    }
    NSNumber *category = self.moduleCategory;
    NSString *field = [setting[@"field"] stringValue];
    NSString *current = setting[@"value"];
    NSString *baseline = [category isEqual:@449] ? String(Fields(self.state[@"LightingBaseline"])[field]) : @"";
    BOOL canRestore = baseline.length && ![baseline isEqualToString:current];
    NSAlert *alert = [NSAlert new];
    alert.messageText = [@"Change " stringByAppendingString:setting[@"label"]];
    NSString *original = baseline.length ? [NSString stringWithFormat:@" Baseline: %@ (lost on disconnect or profile change). Check the factory setting and verify lamp behavior by hand before and after each change.", baseline] : @"";
    alert.informativeText = [NSString stringWithFormat:@"%@ reads %@.%@ Confirm only in Park with ignition on and engine off. MacStream checks speed, RPM and the current value, then writes one setting and reads it back.", self.modulesByCategory[category][@"name"], current, original];
    alert.accessoryView = choice;
    [alert addButtonWithTitle:@"Cancel"];
    [alert addButtonWithTitle:@"Change on Truck"];
    if (canRestore) [alert addButtonWithTitle:[@"Restore " stringByAppendingString:baseline]];
    [alert beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response) {
        BOOL restore = canRestore && response == NSAlertThirdButtonReturn;
        if (!restore && (response != NSAlertSecondButtonReturn || [choice.titleOfSelectedItem isEqualToString:current])) return;
        NSString *target = restore ? baseline : [choice.selectedItem.representedObject stringValue];
        macstream_action(restore ? "customize-restore" : "customize-write", (char *)category.stringValue.UTF8String,
                         (char *)field.UTF8String, (char *)current.UTF8String, (char *)target.UTF8String);
    }];
}

- (void)updateModuleRead {
    if (!self.moduleReadButton) return;
    NSDictionary *module = self.modulesByCategory[self.moduleCategory];
    BOOL demo = [self.state[@"Connected"] boolValue] && [self.state[@"Demo"] boolValue];
    BOOL connected = [self.state[@"Connected"] boolValue] && ([self.state[@"WiCAN"] boolValue] || demo);
    BOOL busy = [self.state[@"Busy"] boolValue], readable = ModuleReadable(module);
    NSDictionary *read = self.state[@"ModuleRead"];
    BOOL thisModule = [read[@"Category"] isEqual:self.moduleCategory];
    NSUInteger count = [self listedIdentifiers];
    self.moduleReadButton.enabled = connected && readable && !busy && count > 0;
    self.moduleReadButton.title = thisModule && !busy ? @"Read Again" : @"Read";
    NSString *raw = @"State readings use Techstream's labels. Numbers use Techstream's format where it is known and show their raw value otherwise.";
    NSString *route = String(read[@"Route"]).length ? [NSString stringWithFormat:@" %@ answered at %@.", module[@"name"], read[@"Route"]] : @"";
    NSString *hint;
    if (thisModule && busy && String(read[@"Status"]).length) {
        hint = String(read[@"Status"]);
    } else if (thisModule && busy) {
        hint = [NSString stringWithFormat:@"Reading %@ of %@ identifiers from %@ with service 0x22 only…",
                read[@"Done"], read[@"Total"], module[@"name"]];
    } else if (thisModule && String(read[@"Error"]).length) {
        hint = String(read[@"Error"]);
    } else if (thisModule && String(read[@"Note"]).length) {
        hint = String(read[@"Note"]);
    } else if (!readable) {
        hint = @"MacStream has no address on the truck for this module yet.";
    } else if (!connected) {
        hint = @"Connect a WiCAN Pro v6 with the truck awake to read these values, or use Try Demo.";
    } else if (thisModule) {
        hint = [NSString stringWithFormat:@"%@ of %@ identifiers returned data at %@. Short fields: %@.%@ %@%@",
                read[@"Replies"], read[@"Total"], DisplayTime(String(read[@"Time"])), read[@"Short"], route, raw,
                demo ? @" Try Demo replays the values captured on this truck; other identifiers show UNAVAILABLE." : @""];
    } else {
        hint = [NSString stringWithFormat:@"Read sends service 0x22 for the %lu %@ in this list. Filter or pick a named list to read fewer. %@",
                (unsigned long)count, count == 1 ? @"identifier" : @"identifiers", raw];
    }
    self.moduleReadHint.stringValue = hint;
    NSDictionary *setting = [self changeableSetting];
    self.moduleChangeButton.hidden = ![self.moduleGroup.titleOfSelectedItem hasPrefix:@"Customize: "];
    self.moduleChangeButton.enabled = setting && [self.state[@"WiCAN"] boolValue] && [self.state[@"Connected"] boolValue] && !busy && ![Fields(self.state[@"ActiveTest"])[@"Running"] boolValue];
    NSString *key = thisModule ? [NSString stringWithFormat:@"%@|%@|%@|%@|%d", self.moduleCategory, read[@"Time"], read[@"Done"], read[@"Note"], busy] : @"";
    if (![key isEqualToString:self.renderedModuleRead]) {
        self.renderedModuleRead = key;
        [self fillReadings];  // keeps the scroll position while values arrive
    }
}

// Double-clicking a reading this truck has answered opens its Signal Map record.
- (void)openReading:(id)sender {
    NSInteger row = self.readingTable.clickedRow;
    NSString *record = row >= 0 ? self.readingRows[row][@"record"] : nil;
    if (!record) return;
    [self openDestination:@{@"row": @([self rowForTitle:@"Signal Map"]),
                            @"filter": [record stringByReplacingOccurrencesOfString:@"|" withString:@" "], @"record": record}];
}

- (void)controlTextDidChange:(NSNotification *)notification {
    if (notification.object == self.catalogSearch) [self filterTundraCatalog];
}

- (void)tundraSectionChanged:(id)sender {
    NSInteger selection = self.tundraSection;
    if (self.pageRow >= 0) self.tundraTitle.stringValue = self.pages[self.pageRow][@"title"];
    [self.tundraSections enumerateObjectsUsingBlock:^(NSView *section, NSUInteger index, BOOL *stop) {
        section.hidden = index != (NSUInteger)selection;
    }];
    if (selection == 3 && !self.catalogScroll.documentView) [self filterTundraCatalog];
    if (selection == 5) {
        self.signalMapHint = nil;
        [self updateTundraPage];
    }
}

- (void)buildTundraPage {
    self.tundraTitle = Label(@"", 20, NSFontWeightSemibold, NSColor.labelColor);
    NSStackView *heading = Stack(NSUserInterfaceLayoutOrientationVertical, 1, @[
        self.tundraTitle, Label(@"2023 Toyota Tundra", 12, NSFontWeightMedium, NSColor.secondaryLabelColor)
    ]);
    self.tundraSession = Label(@"", 11, NSFontWeightSemibold, NSColor.secondaryLabelColor);
    NSView *content = [NSView new];
    self.tundraSections = @[[self tundraDataList], [self tundraActiveTests], [self tundraCustomize], [self tundraCatalog], [self tundraEvidence], [self tundraSignalMap], [self tundraModules]];
    for (NSView *section in self.tundraSections) Fill(content, section, 0, 0);
    NSStackView *workspace = Stack(NSUserInterfaceLayoutOrientationVertical, 14, @[]);
    FullWidth(workspace, Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[heading, Spacer(), self.tundraSession]));
    FullWidth(workspace, content);
    self.page = [NSView new];
    Fill(self.page, workspace, 0, 0);
    Fill(self.host, self.page, 0, 0);
    [self tundraSectionChanged:nil];
}

- (void)updateTruckTest:(BOOL)connected busy:(BOOL)busy {
    if (!self.truckTest) return;
    NSDictionary *run = Fields(self.state[@"ActiveTest"]);
    BOOL testing = [run[@"Running"] boolValue];
    NSInteger index = run.count ? [run[@"Test"] integerValue] : -1;
    NSDictionary *test = index >= 0 && index < (NSInteger)self.activeTests.count ? self.activeTests[index] : nil;
    self.truckTest.enabled = connected && !testing && !busy;
    self.truckTestRun.enabled = connected && (testing || !busy);
    self.truckTestRun.title = testing ? @"Stop" : @"Run for 15 s";
    NSInteger item = [self.truckTest indexOfItemWithRepresentedObject:@(index)];
    if (testing && item >= 0) [self.truckTest selectItemAtIndex:item];
    NSString *readback = String(run[@"Readback"]);
    ShowChip(self.truckTestState, testing ? @"ON" : readback.length && !String(run[@"Error"]).length ? readback : run.count ? @"NOT RUN" : @"READY");
    NSString *name = test ? [NSString stringWithFormat:@"%@ %@", test[@"Module"], test[@"Label"]] : @"";
    if (!connected) {
        self.truckTestStatus.stringValue = @"Connect a WiCAN Pro v6 with the truck stopped and the ignition on. Try Demo simulates the tests below.";
    } else if (busy && !testing) {
        self.truckTestStatus.stringValue = @"Waiting for diagnostics…";
    } else if (testing) {
        self.truckTestStatus.stringValue = [NSString stringWithFormat:@"%@ is under MacStream's control and reads %@. It returns to the truck at %@, or press Stop.",
                                            name, readback, DisplayTime(String(run[@"Ends"]))];
    } else if (String(run[@"Error"]).length) {
        self.truckTestStatus.stringValue = [NSString stringWithFormat:@"%@%@", run[@"Error"],
                                            readback.length ? [NSString stringWithFormat:@" %@ reads %@.", name, readback] : @""];
    } else if (test) {
        self.truckTestStatus.stringValue = [NSString stringWithFormat:@"%@. %@ reads %@ now that the truck has control again.", run[@"Status"], name, readback];
    } else {
        self.truckTestStatus.stringValue = @"Switches one lamp or heater on for up to 15 seconds, then hands it back to the truck. MacStream checks the truck is stopped first. Tests that move, sound, unlock or drive high-voltage parts are not offered yet.";
    }
}

- (void)updateTundraPage {
    BOOL connected = [self.state[@"Connected"] boolValue] && [self.state[@"WiCAN"] boolValue];
    BOOL demo = [self.state[@"Connected"] boolValue] && [self.state[@"Demo"] boolValue];
    BOOL busy = [self.state[@"Busy"] boolValue];
    [self updateTundraEvidence:connected busy:busy];
    [self updateTundraSignalMap:connected || demo busy:busy];
    [self updateTundraSettings];
    [self updateModuleRead];
    self.tundraSession.stringValue = demo ? @"SIMULATED VEHICLE" : connected ? @"WiCAN" : @"OFFLINE";
    self.bodyRead.enabled = self.openingsRead.enabled = connected && !busy;
    NSDictionary *run = Fields(self.state[@"ActiveTest"]);
    BOOL testing = [run[@"Running"] boolValue], blowerTest = run.count && [run[@"Test"] integerValue] == self.blowerTestIndex;
    self.demoLampTest.enabled = demo && !busy;
    self.demoBlower.enabled = (demo || connected) && !busy && !testing;
    self.blowerRun.hidden = !connected;
    self.blowerRun.enabled = connected && (testing ? blowerTest : !busy);
    self.blowerRun.title = testing && blowerTest ? @"Stop" : @"Run for 15 s";
    BOOL running = [self.state[@"DemoLampRunning"] boolValue];
    self.demoLampTest.title = running ? @"Stop Lamp Test" : @"Run Lamp Test";
    NSString *test = String(self.state[@"ActiveTestResult"]);
    NSString *testState = test.length && demo ? test : @"NOT RUN";
    ShowChip(self.lampState, testState);
    self.demoLampResult.stringValue = !demo ? @"Use Try Demo. Live control needs vehicle validation."
        : running ? @"Simulated lamp on. Returns to normal after three seconds."
        : test.length ? @"Simulated lamp returned to normal control." : @"Runs for three seconds. You can stop it early.";
    [self updateTruckTest:connected busy:busy];
    NSInteger level = [self.state[@"DemoBlowerLevel"] integerValue];
    if (demo && self.demoBlower.doubleValue != level) self.demoBlower.integerValue = level;
    NSString *readback = String(run[@"Readback"]);
    self.blowerLevel.stringValue = demo ? [NSString stringWithFormat:@"%ld / 31", (long)level]
        : connected ? [NSString stringWithFormat:@"%ld / 31", (long)self.demoBlower.integerValue] : @"— / 31";
    self.blowerHint.stringValue = demo ? @"Moves the simulated blower through 32 discrete levels."
        : connected && blowerTest && testing ? [NSString stringWithFormat:@"The A/C ECU reads blower level %@. It returns to the truck at %@, or press Stop.",
                                                readback, DisplayTime(String(run[@"Ends"]))]
        : connected && blowerTest && String(run[@"Error"]).length ? String(run[@"Error"])
        : connected && blowerTest ? [NSString stringWithFormat:@"%@. The A/C ECU reads blower level %@ now that the truck has control again.", run[@"Status"], readback]
        : connected ? @"Pick a level from 0 (off) to 31, then Run. MacStream checks the truck is stopped and hands the blower back after 15 seconds. "
                       "0–31 is Toyota's service-manual range; the A/C ECU refuses a level it doesn't accept."
        : @"Techstream range 0–31. Try Demo to adjust the simulated blower.";
    NSString *hint = busy ? @"Waiting for diagnostics…" : connected ? @"Ready to read."
        : @"Connect a WiCAN Pro v6 for locks, rear glass and switch inputs, or use Try Demo.";
    NSString *openingsHint = busy || connected ? hint : demo ? @"Opening probes need a WiCAN session."
        : @"Connect a WiCAN Pro v6 to read the raw door, hood and tailgate contacts while you open and close each one.";
    NSArray *body = Items(self.state[@"Body"]), *openings = Items(self.state[@"Openings"]);
    BOOL hintChanged = ![[hint stringByAppendingString:openingsHint] isEqualToString:self.snapshotHint];
    if (hintChanged || ![body isEqualToArray:self.renderedBody]) {
        ReplaceBodyRows(self.bodySnapshot, body, hint);
        ShowChip(self.bodyStatus, ReadStatus(body));
    }
    if (hintChanged || ![openings isEqualToArray:self.renderedOpenings]) {
        ReplaceBodyRows(self.openingsSnapshot, openings, openingsHint);
        ShowChip(self.openingsStatus, ReadStatus(openings));
    }
    self.snapshotHint = [hint stringByAppendingString:openingsHint];
    self.renderedBody = body;
    self.renderedOpenings = openings;
}

#pragma mark Clear codes

// Modules from the last scan that reported codes, one entry per address: the powertrain's stored,
// pending and permanent lists are one ECU and one clear.
- (NSArray<NSDictionary *> *)clearGroups {
    NSMutableArray *groups = [NSMutableArray new];
    NSMutableDictionary *byAddress = [NSMutableDictionary new];
    for (NSDictionary *module in Items(self.state[@"Modules"])) {
        NSUInteger count = Items(module[@"Codes"]).count;
        if (!count) continue;
        NSString *address = String(module[@"Address"]);
        NSMutableDictionary *group = byAddress[address];
        if (!group) {
            BOOL powertrain = [String(module[@"Name"]) containsString:@"powertrain"];
            group = [@{@"Address": address, @"Name": powertrain ? @"Powertrain ECU" : String(module[@"Name"]), @"Count": @0} mutableCopy];
            byAddress[address] = group;
            [groups addObject:group];
        }
        group[@"Count"] = @([group[@"Count"] integerValue] + count);
    }
    return groups;
}

- (void)showClearCodes:(id)sender {
    if (self.window.attachedSheet || ![self.state[@"Connected"] boolValue]) return;
    NSArray *groups = [self clearGroups];
    if (!groups.count) return;
    NSStackView *content = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    [content.widthAnchor constraintEqualToConstant:460].active = YES;
    FullWidth(content, Label(@"Clear Trouble Codes", 15, NSFontWeightSemibold, NSColor.labelColor));
    FullWidth(content, Note(@"This writes to the modules you choose. They erase their stored and pending codes and freeze frame data, "
                             "and the emissions readiness monitors reset until the vehicle completes its drive cycles. "
                             "Permanent codes stay until the ECU clears them itself."));
    NSMutableArray *choices = [NSMutableArray new];
    for (NSDictionary *group in groups) {
        NSInteger count = [group[@"Count"] integerValue];
        NSButton *choice = [NSButton checkboxWithTitle:[NSString stringWithFormat:@"%@  ·  %@  ·  %ld %@", group[@"Name"], group[@"Address"],
            (long)count, count == 1 ? @"code" : @"codes"] target:self action:@selector(clearChoiceChanged:)];
        choice.identifier = group[@"Address"];
        choice.state = NSControlStateValueOn;
        [choices addObject:choice];
        [content addArrangedSubview:choice];
    }
    self.clearChoices = choices;
    NSString *voltage = String(self.state[@"Voltage"]);
    if (voltage.length) FullWidth(content, Note([NSString stringWithFormat:@"Supply voltage at the last read: %@.", voltage]));
    self.clearConfirm = [NSButton checkboxWithTitle:@"The vehicle is in Park, the engine is off and the ignition is on." target:self action:@selector(clearChoiceChanged:)];
    [content addArrangedSubview:self.clearConfirm];
    FullWidth(content, Note(@"MacStream checks engine speed first and stops if the engine is running. It scans again right after clearing, "
                             "so a code that comes back shows its fault is still present."));
    NSButton *cancel = [NSButton buttonWithTitle:@"Cancel" target:self action:@selector(closeClearSheet:)];
    cancel.keyEquivalent = @"\e";
    self.clearApply = [NSButton buttonWithTitle:@"Clear Codes" target:self action:@selector(applyClearCodes:)];
    self.clearApply.hasDestructiveAction = YES;
    FullWidth(content, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[Spacer(), cancel, self.clearApply]));
    [self clearChoiceChanged:nil];
    NSView *view = [NSView new];
    Fill(view, content, 20, 24);
    self.clearSheet = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 100, 100) styleMask:NSWindowStyleMaskTitled
        backing:NSBackingStoreBuffered defer:NO];
    self.clearSheet.contentView = view;
    [self.clearSheet setContentSize:view.fittingSize];
    [self.window beginSheet:self.clearSheet completionHandler:nil];
}

- (NSArray<NSString *> *)chosenClearAddresses {
    NSMutableArray *addresses = [NSMutableArray new];
    for (NSButton *choice in self.clearChoices) if (choice.state == NSControlStateValueOn) [addresses addObject:choice.identifier];
    return addresses;
}

- (void)clearChoiceChanged:(id)sender {
    self.clearApply.enabled = self.clearConfirm.state == NSControlStateValueOn && [self chosenClearAddresses].count;
}

- (void)applyClearCodes:(id)sender {
    NSString *addresses = [[self chosenClearAddresses] componentsJoinedByString:@","];
    [self closeClearSheet:nil];
    if (!addresses.length) return;
    macstream_action("clear-codes", "", "", "", (char *)addresses.UTF8String);
}

- (void)closeClearSheet:(id)sender {
    [self.window endSheet:self.clearSheet];
    self.clearSheet = nil;
}

#pragma mark Utilities

- (void)readReadiness:(id)sender { [self send:@"readiness"]; }
- (void)checkBus:(id)sender { [self send:@"bus-check"]; }
- (void)readMonitorTests:(id)sender { [self send:@"monitor-tests"]; }
- (void)readCalibrations:(id)sender { [self send:@"calibration-ids"]; }

- (void)discoverIdentifiers:(id)sender {
    if ([Fields(self.state[@"Discovery"])[@"Running"] boolValue]) {
        macstream_action("discover-stop", "", "", "", "");
        return;
    }
    NSString *range = [NSString stringWithFormat:@"%@-%@", Trimmed(self.discoveryFrom.stringValue), Trimmed(self.discoveryTo.stringValue)];
    macstream_action("discover", (char *)self.discoveryModule.titleOfSelectedItem.UTF8String, "", "", (char *)range.UTF8String);
}

- (NSView *)discoveryCard:(BOOL)listen busy:(BOOL)busy {
    if (!self.discoveryModule) {
        self.discoveryModule = [NSPopUpButton new];
        self.discoveryModule.accessibilityLabel = @"Module to search";
        [self.discoveryModule.widthAnchor constraintEqualToConstant:220].active = YES;
        [self.discoveryModule addItemsWithTitles:JSONItems(macstream_readable_modules())];
        [self.discoveryModule selectItemWithTitle:@"Main Body"];
        self.discoveryFrom = [NSTextField textFieldWithString:@"1000"];
        self.discoveryTo = [NSTextField textFieldWithString:@"10FF"];
        self.discoveryFrom.accessibilityLabel = @"First identifier, hex";
        self.discoveryTo.accessibilityLabel = @"Last identifier, hex";
        for (NSTextField *field in @[self.discoveryFrom, self.discoveryTo]) {
            field.font = [NSFont monospacedSystemFontOfSize:13 weight:NSFontWeightRegular];
            [field.widthAnchor constraintEqualToConstant:60].active = YES;
        }
    }
    NSDictionary *run = Fields(self.state[@"Discovery"]);
    BOOL running = [run[@"Running"] boolValue];
    NSButton *go = [NSButton buttonWithTitle:running ? @"Stop" : @"Find Identifiers" target:self action:@selector(discoverIdentifiers:)];
    go.enabled = running || (listen && !busy);
    self.discoveryModule.enabled = self.discoveryFrom.enabled = self.discoveryTo.enabled = !running;
    NSStackView *card = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    FullWidth(card, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[CardTitle(@"Identifier discovery"), Spacer(),
        self.discoveryModule, self.discoveryFrom, Label(@"to", 13, NSFontWeightRegular, NSColor.secondaryLabelColor), self.discoveryTo, go]));
    NSArray *rows = Items(run[@"Rows"]);
    NSMutableArray *unlisted = [NSMutableArray new];
    for (NSDictionary *row in rows) if ([String(row[@"Detail"]) hasPrefix:@"Not in catalog"]) [unlisted addObject:row];
    NSString *error = String(run[@"Error"]);
    if (running) {
        NSInteger done = [run[@"Done"] integerValue], total = [run[@"Total"] integerValue];
        NSTimeInterval elapsed = -[[[NSISO8601DateFormatter new] dateFromString:String(run[@"Time"])] timeIntervalSinceNow];
        NSString *left = done > 0 && elapsed > 1 ? [NSString stringWithFormat:@" · about %.0f min left", ceil((total - done) * elapsed / done / 60)] : @"";
        FullWidth(card, Label([NSString stringWithFormat:@"Reading %ld of %ld from %@ with service 0x22 only%@ · %lu found",
            (long)done, (long)total, run[@"Module"], left, (unsigned long)rows.count], 12, NSFontWeightRegular, NSColor.secondaryLabelColor));
    } else if (String(run[@"Time"]).length) {
        FullWidth(card, Label([NSString stringWithFormat:@"%@ %@–%@%@ · %ld read · %lu exist · %lu not in the Techstream catalog · %@",
            run[@"Module"], run[@"From"], run[@"To"], String(run[@"Route"]).length ? [@" at " stringByAppendingString:run[@"Route"]] : @"",
            (long)[run[@"Done"] integerValue], (unsigned long)rows.count, (unsigned long)unlisted.count, DisplayTime(String(run[@"Time"]))],
            12, NSFontWeightRegular, NSColor.secondaryLabelColor));
    }
    if (error.length) FullWidth(card, Note(error));
    if (!String(run[@"Time"]).length && !error.length) {
        FullWidth(card, Note(listen ? @"Reads each identifier in the range from the chosen module with service 0x22 and lists the ones that exist "
                                       "but aren't in Toyota's Techstream catalog. It never writes. Keep the ignition on; a run covers at most 4096 identifiers."
                                    : @"Needs a WiCAN connection with the truck awake. Try Demo searches the records captured on this truck."));
    }
    NSUInteger shown = MIN(unlisted.count, (NSUInteger)100);
    for (NSDictionary *row in [unlisted subarrayWithRange:NSMakeRange(0, shown)]) {
        NSTextField *identifier = Label(String(row[@"Name"]), 13, NSFontWeightRegular, NSColor.labelColor);
        identifier.font = [NSFont monospacedSystemFontOfSize:13 weight:NSFontWeightRegular];
        NSString *detail = [String(row[@"Detail"]) stringByReplacingOccurrencesOfString:@"Not in catalog · " withString:@""];
        NSTextField *value = Label(detail, 13, NSFontWeightRegular, NSColor.labelColor);
        value.font = [NSFont monospacedSystemFontOfSize:13 weight:NSFontWeightRegular];
        value.selectable = YES;
        value.lineBreakMode = NSLineBreakByTruncatingTail;
        value.toolTip = detail;
        NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[identifier, ChipCell(String(row[@"Status"]), 90), value, Spacer()]);
        [line.heightAnchor constraintEqualToConstant:22].active = YES;
        FullWidth(card, line);
    }
    if (unlisted.count > shown) FullWidth(card, Note([NSString stringWithFormat:@"Showing the first %lu. Export the run from Saved Data for the rest.", (unsigned long)shown]));
    if (rows.count && !running) FullWidth(card, Note(@"Saved Data keeps every identifier that exists, including the catalog ones, for comparing runs and exporting as CSV."));
    return Card(card);
}

- (void)buildUtilitiesPage {
    self.utilitiesScroll = Scroller();
    self.utilitiesKey = nil;
    NSStackView *body = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(body, Label(@"Utilities", 20, NSFontWeightSemibold, NSColor.labelColor));
    FullWidth(body, Note(@"Read-only checks. To clear trouble codes, use Clear Codes on Trouble Codes."));
    FullWidth(body, self.utilitiesScroll);
    self.page = [NSView new];
    Fill(self.page, body, 0, 0);
    Fill(self.host, self.page, 0, 0);
}

// Rebuilt only when what it shows changes, since render runs on every state update.
- (void)updateUtilitiesPage {
    NSDictionary *state = self.state;
    NSArray *shown = @[@(self.tundraShown), state[@"Connected"] ?: @NO, state[@"Busy"] ?: @NO, state[@"Demo"] ?: @NO, state[@"WiCAN"] ?: @NO,
        state[@"Voltage"] ?: @"", state[@"Readiness"] ?: @"", state[@"ReadinessError"] ?: @"", state[@"ReadinessTime"] ?: @"",
        state[@"BusCheck"] ?: @"", state[@"BusCheckError"] ?: @"", state[@"BusCheckTime"] ?: @"",
        state[@"MonitorTests"] ?: @"", state[@"MonitorTestsError"] ?: @"", state[@"MonitorTestsTime"] ?: @"",
        state[@"Calibrations"] ?: @"", state[@"CalibrationsError"] ?: @"", state[@"CalibrationsTime"] ?: @"", state[@"Discovery"] ?: @""];
    NSString *key = shown.description;
    if ([key isEqualToString:self.utilitiesKey]) return;
    self.utilitiesKey = key;
    BOOL connected = [state[@"Connected"] boolValue], busy = [state[@"Busy"] boolValue];
    BOOL listen = connected && ([state[@"WiCAN"] boolValue] || [state[@"Demo"] boolValue]);
    NSStackView *cards = Stack(NSUserInterfaceLayoutOrientationVertical, 14, @[]);

    NSButton *readiness = [NSButton buttonWithTitle:@"Read Monitors" target:self action:@selector(readReadiness:)];
    readiness.enabled = connected && !busy;
    NSStackView *monitors = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    FullWidth(monitors, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[CardTitle(@"Readiness monitors"), Spacer(), readiness]));
    NSDictionary *ready = Fields(state[@"Readiness"]);
    NSString *readinessError = String(state[@"ReadinessError"]);
    if (readinessError.length) {
        FullWidth(monitors, Note([@"The powertrain ECU didn't return readiness: " stringByAppendingString:readinessError]));
    } else if (!ready.count) {
        FullWidth(monitors, Note(connected ? @"Select Read Monitors to see which emissions self-tests have completed since codes were last cleared."
                                           : @"Connect to the vehicle to read its emissions readiness monitors."));
    } else {
        NSInteger codes = [ready[@"Codes"] integerValue];
        NSTextField *summary = Label([NSString stringWithFormat:@"%ld emissions %@ · %@ · read %@", (long)codes, codes == 1 ? @"code" : @"codes",
            String(ready[@"Ignition"]), DisplayTime(String(state[@"ReadinessTime"]))], 12, NSFontWeightRegular, NSColor.secondaryLabelColor);
        FullWidth(monitors, Stack(NSUserInterfaceLayoutOrientationHorizontal, 10, @[
            Label(@"Check engine lamp", 13, NSFontWeightMedium, NSColor.labelColor), Spacer(), ChipCell([ready[@"MIL"] boolValue] ? @"LAMP ON" : @"LAMP OFF", 110)]));
        FullWidth(monitors, summary);
        NSUInteger incomplete = 0;
        for (NSDictionary *monitor in Items(ready[@"Monitors"])) {
            BOOL complete = [monitor[@"Complete"] boolValue];
            incomplete += !complete;
            NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 10, @[
                Label(String(monitor[@"Name"]), 13, NSFontWeightRegular, NSColor.labelColor), Spacer(), ChipCell(complete ? @"COMPLETE" : @"INCOMPLETE", 110)]);
            [line.heightAnchor constraintEqualToConstant:22].active = YES;
            FullWidth(monitors, line);
        }
        FullWidth(monitors, Note(incomplete ? [NSString stringWithFormat:@"%lu %@ still to run. They complete during normal driving; most inspections allow one or two incomplete.",
                                                (unsigned long)incomplete, incomplete == 1 ? @"monitor has" : @"monitors have"]
                                             : @"Every supported monitor has completed."));
    }
    FullWidth(cards, Card(monitors));

    NSButton *readTests = [NSButton buttonWithTitle:@"Read Test Results" target:self action:@selector(readMonitorTests:)];
    readTests.enabled = connected && !busy;
    NSStackView *results = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    FullWidth(results, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[CardTitle(@"Emissions test results"), Spacer(), readTests]));
    NSArray *tests = Items(state[@"MonitorTests"]);
    NSString *testsError = String(state[@"MonitorTestsError"]);
    if (testsError.length) FullWidth(results, Note([@"The powertrain ECU didn't return every test result: " stringByAppendingString:testsError]));
    if (!tests.count && !testsError.length) {
        FullWidth(results, Note(String(state[@"MonitorTestsTime"]).length ? @"The powertrain ECU reported no test results."
            : connected ? @"Select Read Test Results to see the value and limits of each emissions self-test the ECU last ran (OBD-II mode 06)."
                        : @"Connect to the vehicle to read its emissions test results."));
    }
    if (tests.count) {
        NSUInteger failed = 0;
        for (NSDictionary *test in tests) failed += [test[@"Result"] isEqualToString:@"Fail"];
        FullWidth(results, Label([NSString stringWithFormat:@"%lu %@ · %lu failed · read %@", (unsigned long)tests.count, tests.count == 1 ? @"result" : @"results",
            (unsigned long)failed, DisplayTime(String(state[@"MonitorTestsTime"]))], 12, NSFontWeightRegular, NSColor.secondaryLabelColor));
        NSString *group = nil;
        for (NSDictionary *test in tests) {
            if (![String(test[@"Monitor"]) isEqualToString:group]) {
                group = String(test[@"Monitor"]);
                FullWidth(results, Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[
                    Label(group, 13, NSFontWeightSemibold, NSColor.labelColor), Spacer(),
                    ValueCell(@"Value", 80, YES), ValueCell(@"Minimum", 80, YES), ValueCell(@"Maximum", 80, YES), ValueCell(@"Unit", 50, YES), ChipCell(@"", 60)]));
            }
            NSTextField *name = Label(String(test[@"Name"]), 13, NSFontWeightRegular, NSColor.labelColor);
            name.toolTip = String(test[@"ID"]);
            NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[name, Spacer(),
                ValueCell(String(test[@"Value"]), 80, NO), ValueCell(String(test[@"Minimum"]), 80, NO), ValueCell(String(test[@"Maximum"]), 80, NO),
                ValueCell(String(test[@"Unit"]), 50, NO), ChipCell([String(test[@"Result"]) uppercaseString], 60)]);
            [line.heightAnchor constraintEqualToConstant:22].active = YES;
            FullWidth(results, line);
        }
        FullWidth(results, Note(@"Names and scaling come from Toyota's Techstream catalog; hover a name for its monitor, test and scaling IDs. "
                                 "A result without a unit or verdict isn't in the catalog and shows the ECU's raw words. "
                                 "Results are from the last time each test ran, and a test that hasn't run since codes were cleared may show zeros."));
    }
    FullWidth(cards, Card(results));

    NSButton *readCalibrations = [NSButton buttonWithTitle:@"Read Calibration IDs" target:self action:@selector(readCalibrations:)];
    readCalibrations.enabled = connected && !busy;
    NSStackView *software = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    FullWidth(software, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[CardTitle(@"Calibration IDs"), Spacer(), readCalibrations]));
    NSArray *calibrations = Items(state[@"Calibrations"]);
    NSString *calibrationsError = String(state[@"CalibrationsError"]);
    if (calibrationsError.length) {
        FullWidth(software, Note([@"The powertrain ECU didn't return calibration IDs: " stringByAppendingString:calibrationsError]));
    } else if (!calibrations.count) {
        FullWidth(software, Note(connected ? @"Select Read Calibration IDs to see the software calibrations in the powertrain ECU (OBD-II mode 09)."
                                           : @"Connect to the vehicle to read its calibration IDs."));
    } else {
        FullWidth(software, Label([@"Read " stringByAppendingString:DisplayTime(String(state[@"CalibrationsTime"]))], 12, NSFontWeightRegular, NSColor.secondaryLabelColor));
        FullWidth(software, Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[
            Label(@"Calibration ID", 11, NSFontWeightSemibold, NSColor.secondaryLabelColor), Spacer(), ValueCell(@"CVN", 100, YES)]));
        for (NSDictionary *calibration in calibrations) {
            NSTextField *identifier = Label(String(calibration[@"ID"]), 13, NSFontWeightRegular, NSColor.labelColor);
            identifier.font = [NSFont monospacedSystemFontOfSize:13 weight:NSFontWeightRegular];
            identifier.selectable = YES;
            NSString *cvn = String(calibration[@"CVN"]);
            NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[identifier, Spacer(), ValueCell(cvn.length ? cvn : @"—", 100, NO)]);
            [line.heightAnchor constraintEqualToConstant:22].active = YES;
            FullWidth(software, line);
        }
        FullWidth(software, Note(@"Compare an ID with Toyota's service bulletins to see whether a reflash applies; MacStream can't check for updates. "
                                  "The CVN is a checksum of that calibration, which emissions inspections use to spot modified software."));
    }
    FullWidth(cards, Card(software));

    NSString *voltage = String(state[@"Voltage"]);
    NSTextField *volts = Label(voltage.length && connected ? voltage : @"—", 22, NSFontWeightSemibold, NSColor.labelColor);
    double value = voltage.doubleValue;
    if (connected && voltage.length && (value < 12.0 || value > 15.0)) volts.textColor = NSColor.systemOrangeColor;
    NSStackView *supply = Stack(NSUserInterfaceLayoutOrientationVertical, 8, @[CardTitle(@"Supply voltage"), Stat(volts, @"CONTROL MODULE")]);
    FullWidth(supply, Note(@"From the powertrain ECU (PID 0x42) on connecting, before each health check or code clear, and with every Live Data sample. "
                            "It also shows in the status bar. Below 12 V with the engine off, charge the battery before long sessions."));
    FullWidth(cards, Card(supply));

    NSButton *check = [NSButton buttonWithTitle:@"Listen 10 Seconds" target:self action:@selector(checkBus:)];
    check.enabled = listen && !busy;
    NSStackView *bus = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    FullWidth(bus, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[CardTitle(@"CAN bus check"), Spacer(), check]));
    NSArray *frames = Items(state[@"BusCheck"]);
    NSString *busError = String(state[@"BusCheckError"]);
    if (busError.length) FullWidth(bus, Note(busError));
    if (!frames.count && !busError.length) {
        FullWidth(bus, Note(listen ? @"Listens to the WiCAN CAN monitor and counts frames per ID. Nothing is sent on the bus."
                                   : @"Needs a WiCAN connection, which can listen to the bus without sending. Try Demo shows simulated traffic."));
    }
    if (frames.count) {
        NSInteger total = 0;
        for (NSDictionary *frame in frames) total += [frame[@"Frames"] integerValue];
        FullWidth(bus, Label([NSString stringWithFormat:@"%lu IDs · %ld frames in %@ s · %@%@", (unsigned long)frames.count, (long)total, state[@"BusCheckSeconds"],
            DisplayTime(String(state[@"BusCheckTime"])), [state[@"Demo"] boolValue] ? @" · simulated" : @""], 12, NSFontWeightRegular, NSColor.secondaryLabelColor));
        FullWidth(bus, Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[
            Label(@"ID", 11, NSFontWeightSemibold, NSColor.secondaryLabelColor), Spacer(),
            ValueCell(@"Bytes", 60, YES), ValueCell(@"Frames", 80, YES), ValueCell(@"Rate (Hz)", 80, YES), ValueCell(@"Changing bytes", 130, YES)]));
        for (NSDictionary *frame in frames) {
            NSTextField *identifier = Label(String(frame[@"ID"]), 13, NSFontWeightRegular, NSColor.labelColor);
            identifier.font = [NSFont monospacedSystemFontOfSize:13 weight:NSFontWeightRegular];
            NSString *changing = String(frame[@"Changing"]);
            NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[identifier, Spacer(),
                ValueCell([frame[@"Length"] stringValue], 60, NO), ValueCell([frame[@"Frames"] stringValue], 80, NO),
                ValueCell(Reading([frame[@"Rate"] doubleValue]), 80, NO), ValueCell(changing.length ? changing : @"none", 130, NO)]);
            [line.heightAnchor constraintEqualToConstant:22].active = YES;
            FullWidth(bus, line);
        }
        FullWidth(bus, Note(@"Changing bytes are numbered from 0. An ID whose bytes never change may still carry meaning, such as a state that didn't change while listening."));
    }
    FullWidth(cards, Card(bus));
    if (self.tundraShown) FullWidth(cards, [self discoveryCard:listen busy:busy]);

    NSRect oldBounds = self.utilitiesScroll.contentView.bounds;
    [self.host layoutSubtreeIfNeeded];
    SetDocument(self.utilitiesScroll, cards);
    [self.utilitiesScroll.contentView scrollToPoint:[self.utilitiesScroll.contentView constrainBoundsRect:oldBounds].origin];
    [self.utilitiesScroll reflectScrolledClipView:self.utilitiesScroll.contentView];
}

#pragma mark About

- (void)showAbout:(id)sender {
    char *text = macstream_about();
    NSMutableString *credits = [NSMutableString stringWithUTF8String:text];
    free(text);
    if ([self.state[@"Connected"] boolValue]) [credits appendFormat:@"\nConnected adapter: %@", String(self.state[@"Adapter"])];
    NSMutableParagraphStyle *centered = [NSMutableParagraphStyle new];
    centered.alignment = NSTextAlignmentCenter;
    NSAttributedString *body = [[NSAttributedString alloc] initWithString:credits attributes:@{
        NSFontAttributeName: [NSFont systemFontOfSize:11], NSForegroundColorAttributeName: NSColor.secondaryLabelColor,
        NSParagraphStyleAttributeName: centered}];
    [NSApp orderFrontStandardAboutPanelWithOptions:@{NSAboutPanelOptionCredits: body}];
}

#pragma mark Settings

- (void)applyAppSettings {
    NSUserDefaults *settings = NSUserDefaults.standardUserDefaults;
    [settings registerDefaults:@{@"UsageStatistics": @YES}];
    macstream_action("usage-stats", "", "", "", [settings boolForKey:@"UsageStatistics"] ? "on" : "off");
    NSInteger interval = [settings integerForKey:@"LiveInterval"] ?: 1000;
    macstream_action("live-interval", "", "", "", (char *)@(interval).stringValue.UTF8String);
    macstream_action("logging", "", "", "", [settings boolForKey:@"DiagnosticLogging"] ? "on" : "off");
}

- (void)showSettings:(id)sender {
    NSUserDefaults *settings = NSUserDefaults.standardUserDefaults;
    if (!self.settingsWindow) {
        self.settingsAdapter = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:NO];
        for (NSMenuItem *item in self.driver.itemArray) {
            [self.settingsAdapter addItemWithTitle:item.title];
            self.settingsAdapter.lastItem.representedObject = item.representedObject;
        }
        self.settingsAdapter.accessibilityLabel = @"Default adapter";
        self.settingsAdapter.target = self;
        self.settingsAdapter.action = @selector(defaultAdapterChanged:);
        NSSegmentedControl *(^choice)(NSString *, NSArray<NSString *> *) = ^NSSegmentedControl *(NSString *key, NSArray<NSString *> *labels) {
            NSSegmentedControl *control = [NSSegmentedControl segmentedControlWithLabels:labels trackingMode:NSSegmentSwitchTrackingSelectOne
                target:self action:@selector(unitChanged:)];
            control.identifier = key;
            control.accessibilityLabel = [key isEqualToString:@"SpeedUnit"] ? @"Speed unit" : @"Temperature unit";
            NSUInteger index = [labels indexOfObject:[settings stringForKey:key] ?: labels[0]];
            control.selectedSegment = index == NSNotFound ? 0 : index;
            return control;
        };
        NSPopUpButton *interval = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:NO];
        for (NSArray *option in @[@[@"Every 0.5 seconds", @500], @[@"Every second", @1000], @[@"Every 2 seconds", @2000], @[@"Every 5 seconds", @5000]]) {
            [interval addItemWithTitle:option[0]];
            interval.lastItem.tag = [option[1] integerValue];
        }
        [interval selectItemWithTag:[settings integerForKey:@"LiveInterval"] ?: 1000];
        interval.accessibilityLabel = @"Live Data refresh interval";
        interval.target = self;
        interval.action = @selector(intervalChanged:);
        NSButton *logging = [NSButton checkboxWithTitle:@"Write each diagnostic request and reply to a log" target:self action:@selector(loggingChanged:)];
        logging.state = [settings boolForKey:@"DiagnosticLogging"] ? NSControlStateValueOn : NSControlStateValueOff;
        self.logNote = Note(@"For troubleshooting an adapter or a module that doesn't answer. Saved in Logs/MacStream in your Library folder.");
        [self.logNote.widthAnchor constraintEqualToConstant:330].active = YES;
        NSStackView *log = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[logging, self.logNote,
            [NSButton buttonWithTitle:@"Show Log in Finder" target:self action:@selector(showLog:)]]);
        NSButton *usage = [NSButton checkboxWithTitle:@"Send anonymous usage statistics" target:self action:@selector(usageChanged:)];
        usage.state = [settings boolForKey:@"UsageStatistics"] ? NSControlStateValueOn : NSControlStateValueOff;
        NSTextField *usageNote = Note(@"Sent to telemetry.n8ce.com, run by n8ce, LLC, the company of MacStream's author, Thomas Inks. Pages you open, actions you run, the adapter type, profile and app and macOS versions. Never VINs, readings or saved data.");
        [usageNote.widthAnchor constraintEqualToConstant:330].active = YES;
        NSTextField *(^name)(NSString *) = ^NSTextField *(NSString *text) { return Label(text, 13, NSFontWeightRegular, NSColor.labelColor); };
        NSGridView *grid = [NSGridView gridViewWithViews:@[
            @[name(@"Default adapter:"), self.settingsAdapter],
            @[name(@"Speed:"), choice(@"SpeedUnit", @[@"km/h", @"mph"])],
            @[name(@"Temperature:"), choice(@"TemperatureUnit", @[@"°C", @"°F"])],
            @[name(@"Live Data refresh:"), interval],
            @[name(@"Diagnostic logging:"), log],
            @[name(@"Usage statistics:"), Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[usage, usageNote])],
        ]];
        grid.rowSpacing = 14;
        grid.columnSpacing = 10;
        grid.rowAlignment = NSGridRowAlignmentFirstBaseline;
        [grid columnAtIndex:0].xPlacement = NSGridCellPlacementTrailing;
        NSView *content = [NSView new];
        Fill(content, grid, 22, 28);
        self.settingsWindow = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 100, 100)
            styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
        self.settingsWindow.title = @"Settings";
        self.settingsWindow.releasedWhenClosed = NO;
        self.settingsWindow.contentView = content;
        [self.settingsWindow setContentSize:content.fittingSize];
        [self.settingsWindow center];
    }
    NSString *driver = [settings stringForKey:@"Driver"] ?: self.driver.selectedItem.representedObject;
    for (NSMenuItem *item in self.settingsAdapter.itemArray)
        if ([item.representedObject isEqual:driver]) [self.settingsAdapter selectItem:item];
    [self.settingsWindow makeKeyAndOrderFront:nil];
}

- (void)defaultAdapterChanged:(NSPopUpButton *)sender {
    [NSUserDefaults.standardUserDefaults setObject:sender.selectedItem.representedObject forKey:@"Driver"];
    if ([self.state[@"Connected"] boolValue]) return; // the Home form follows once the session ends
    [self.driver selectItemAtIndex:sender.indexOfSelectedItem];
    [self driverChanged:nil];
}

- (void)unitChanged:(NSSegmentedControl *)sender {
    [NSUserDefaults.standardUserDefaults setObject:[sender labelForSegment:sender.selectedSegment] forKey:sender.identifier];
    // A recording's header names its units, so a change ends it rather than mixing units in one file.
    [self stopRecording];
    [self render];
    if (self.tab == 2 && self.frozenSignals) [self renderRows:NO];
}

- (void)intervalChanged:(NSPopUpButton *)sender {
    [NSUserDefaults.standardUserDefaults setInteger:sender.selectedTag forKey:@"LiveInterval"];
    [self applyAppSettings];
}

- (void)loggingChanged:(NSButton *)sender {
    [NSUserDefaults.standardUserDefaults setBool:sender.state == NSControlStateValueOn forKey:@"DiagnosticLogging"];
    [self applyAppSettings];
}

- (void)usageChanged:(NSButton *)sender {
    [NSUserDefaults.standardUserDefaults setBool:sender.state == NSControlStateValueOn forKey:@"UsageStatistics"];
    [self applyAppSettings];
}

- (void)showLog:(id)sender {
    char *path = macstream_log_path();
    NSString *log = [NSString stringWithUTF8String:path];
    free(path);
    if ([NSFileManager.defaultManager fileExistsAtPath:log]) [NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:@[[NSURL fileURLWithPath:log]]];
    else self.logNote.stringValue = @"No log yet. Turn logging on, then connect and read the vehicle.";
}

#pragma mark Select Vehicle

- (void)selectVehicle:(id)sender {
    if (self.window.attachedSheet || ![self canChangeVehicle]) return;
    self.vehicleSheetInfo = Note(@"");
    self.vehicleSheetInfo.selectable = YES;
    self.vehicleSheetRead = [NSButton buttonWithTitle:@"Read VIN" target:self action:@selector(readVIN:)];
    self.vehicleSheetContext = nil;
    NSButton *cancel = [NSButton buttonWithTitle:@"Cancel" target:self action:@selector(closeVehicleSheet:)];
    cancel.keyEquivalent = @"\e";
    self.vehicleSheetSave = [NSButton buttonWithTitle:@"Use This Vehicle" target:self action:@selector(saveVehicle:)];
    self.vehicleSheetSave.keyEquivalent = @"\r";
    NSStackView *content = Stack(NSUserInterfaceLayoutOrientationVertical, 12, @[]);
    [content.widthAnchor constraintEqualToConstant:440].active = YES;
    FullWidth(content, Label(@"Select Vehicle", 15, NSFontWeightSemibold, NSColor.labelColor));
    FullWidth(content, self.vehicleSheetInfo);
    [content addArrangedSubview:self.vehicleSheetRead];
    NSMutableArray *choices = [NSMutableArray new];
    for (NSArray *option in @[
        @[@"standard", @"Default. Checks the powertrain only, using standard OBD-II trouble codes and live data."],
        @[@"other", @"Uses the original fixed-address UDS module scan. Not all Toyotas use these addresses."],
        @[@"tundra", @"Adds Tundra modules, Data List, Active Tests, Customize, Signal Map, ECU Evidence, Catalog and identifier discovery."],
    ]) {
        NSButton *choice = [NSButton radioButtonWithTitle:ProfileTitle(option[0]) target:self action:@selector(vehicleChoice:)];
        choice.identifier = option[0];
        [choices addObject:choice];
        NSTextField *note = Note(option[1]);
        [note.widthAnchor constraintEqualToConstant:420].active = YES;
        FullWidth(content, Stack(NSUserInterfaceLayoutOrientationVertical, 3, @[choice, note]));
    }
    self.vehicleChoices = choices;
    FullWidth(content, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[Spacer(), cancel, self.vehicleSheetSave]));
    NSView *view = [NSView new];
    Fill(view, content, 20, 24);
    self.vehicleSheet = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 100, 100) styleMask:NSWindowStyleMaskTitled
        backing:NSBackingStoreBuffered defer:NO];
    self.vehicleSheet.contentView = view;
    [self updateVehicleSheet];
    [self.window beginSheet:self.vehicleSheet completionHandler:nil];
}

- (void)updateVehicleSheet {
    BOOL connected = [self.state[@"Connected"] boolValue];
    BOOL kwp = [self.driver.selectedItem.representedObject isEqual:@"kwp"];
    NSString *vin = connected ? String(self.state[@"VIN"]) : @"";
    NSString *profile = [self vehicleProfile];
    NSArray *context = @[@(connected), vin, profile];
    BOOL enabled = [self canChangeVehicle];
    self.vehicleSheetSave.enabled = self.vehicleSheetRead.enabled = enabled;
    for (NSButton *choice in self.vehicleChoices) choice.enabled = enabled;
    if ([context isEqualToArray:self.vehicleSheetContext]) return;
    self.vehicleSheetContext = context;
    for (NSButton *choice in self.vehicleChoices) choice.state = [choice.identifier isEqual:profile];
    self.vehicleSheetSave.title = connected ? @"Use This Vehicle" : @"Preview";
    self.vehicleSheetRead.hidden = !connected || vin.length || kwp;
    NSDictionary *info = [self vinInfo];
    NSMutableArray *lines = [NSMutableArray new];
    if (!connected) {
        [lines addObject:@"Preview only. Connections start with Standard OBD-II. MacStream restores a saved profile when it reads a matching VIN."];
    } else if (!vin.length) {
        [lines addObject:kwp ? @"K-line ECUs don't report a VIN. This choice lasts until disconnect."
                             : @"No VIN yet. This choice lasts until a VIN is read or you disconnect. To save it, read the VIN first."];
    } else {
        [lines addObject:[@"VIN  " stringByAppendingString:vin]];
        if (![info[@"Valid"] boolValue]) {
            [lines addObject:@"Invalid VIN. MacStream won't save this choice."];
        } else {
            NSMutableArray *facts = [NSMutableArray new];
            if ([info[@"ModelYear"] integerValue]) [facts addObject:[NSString stringWithFormat:@"%@ model year", info[@"ModelYear"]]];
            [facts addObject:String(info[@"Manufacturer"]).length ? info[@"Manufacturer"] : [@"Manufacturer code " stringByAppendingString:String(info[@"WMI"])]];
            NSString *country = String(info[@"Country"]);
            [facts addObject:country.length ? [NSString stringWithFormat:@"%@, %@", country, String(info[@"Region"])] : String(info[@"Region"])];
            [lines addObject:[facts componentsJoinedByString:@" · "]];
            [lines addObject:[info[@"CheckDigitOK"] boolValue] ? @"Check digit matches." : @"Check digit doesn't match, so a character may have been misread."];
            [lines addObject:[info[@"CheckDigitOK"] boolValue] ? @"Confirm the model yourself. MacStream saves your choice for this VIN only."
                : @"This choice applies to this connection only. Check the VIN before changing settings."];
        }
    }
    self.vehicleSheetInfo.stringValue = [lines componentsJoinedByString:@"\n"];
    [self.vehicleSheet setContentSize:self.vehicleSheet.contentView.fittingSize];
}

- (void)vehicleChoice:(NSButton *)sender {
    // Separate stacks don't form an AppKit radio group.
    for (NSButton *choice in self.vehicleChoices) choice.state = choice == sender;
}

- (void)readVIN:(id)sender { [self send:@"read-vin"]; }

- (void)saveVehicle:(id)sender {
    if (![self canChangeVehicle]) return;
    NSString *profile = @"standard";
    for (NSButton *choice in self.vehicleChoices) if (choice.state == NSControlStateValueOn) profile = choice.identifier;
    if ([self.state[@"Connected"] boolValue]) {
        NSString *vin = String(self.state[@"VIN"]);
        if ([[self vinInfo][@"CheckDigitOK"] boolValue]) {
            [NSUserDefaults.standardUserDefaults setObject:profile forKey:[@"VehicleProfile." stringByAppendingString:vin]];
            self.handledVIN = vin;
        }
        [self requestProfile:profile forVIN:vin];
    } else {
        self.previewProfile = profile;
    }
    [self closeVehicleSheet:nil];
    [self render];
}

- (void)closeVehicleSheet:(id)sender {
    [self.window endSheet:self.vehicleSheet];
    self.vehicleSheet = nil;
}

#pragma mark Connection assistant

- (NSView *)buildAssistant {
    NSStackView *guide = Stack(NSUserInterfaceLayoutOrientationVertical, 8, @[]);
    FullWidth(guide, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[CardTitle(@"Getting started"), Spacer(),
        [NSButton buttonWithTitle:@"Done" target:self action:@selector(closeAssistant:)]]));
    NSMutableArray *icons = [NSMutableArray new], *steps = [NSMutableArray new];
    self.assistantReadVIN = [NSButton buttonWithTitle:@"Read VIN" target:self action:@selector(readVIN:)];
    for (NSInteger i = 0; i < 3; i++) {
        NSImageView *icon = [NSImageView new];
        icon.symbolConfiguration = [NSImageSymbolConfiguration configurationWithPointSize:15 weight:NSFontWeightRegular];
        [icon.widthAnchor constraintEqualToConstant:20].active = YES;
        NSTextField *text = Note(@"");
        text.textColor = NSColor.labelColor;
        NSStackView *step = Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[icon, text]);
        step.alignment = NSLayoutAttributeFirstBaseline;
        if (i == 2) [step addArrangedSubview:self.assistantReadVIN];
        FullWidth(guide, step);
        [icons addObject:icon];
        [steps addObject:text];
    }
    FullWidth(guide, Note(@"MacStream sends anonymous usage statistics, never VINs or readings, to n8ce, LLC, the author's company. Turn them off in MacStream > Settings."));
    self.assistantIcons = icons;
    self.assistantSteps = steps;
    self.assistant = Card(guide);
    return self.assistant;
}

// Three steps from the live state: choose the adapter, check it answers, read the VIN.
- (void)updateAssistant {
    self.assistant.hidden = [NSUserDefaults.standardUserDefaults boolForKey:@"AssistantDone"];
    if (self.assistant.hidden) return;
    BOOL connected = [self.state[@"Connected"] boolValue], busy = [self.state[@"Busy"] boolValue];
    NSString *status = String(self.state[@"Status"]), *vin = String(self.state[@"VIN"]), *details = String(self.state[@"Details"]);
    BOOL failed = [status isEqualToString:@"Connection failed"], kwp = [self.driver.selectedItem.representedObject isEqual:@"kwp"];
    // Each step: 0 to do, 1 done, 2 needs attention, 3 working.
    NSArray *steps = @[
        connected && [self.state[@"Demo"] boolValue] ? @[@1, @"Demo session, so no adapter is needed."] :
        connected ? @[@1, [@"Adapter: " stringByAppendingString:self.driver.selectedItem.title]] :
        @[@(failed || busy), [NSString stringWithFormat:@"Choose your adapter below (now %@) and fill in its address if MacStream can't find it. To look around first, select Try Demo in the toolbar.",
            self.driver.selectedItem.title]],
        connected && [status isEqualToString:@"Adapter connected"] ? @[@2, [@"The adapter answered but the vehicle didn't: " stringByAppendingString:details]] :
        connected ? @[@1, [NSString stringWithFormat:@"Connected to %@.", String(self.state[@"Adapter"])]] :
        failed ? @[@2, [NSString stringWithFormat:@"The adapter didn't answer: %@ Check the address, cable or Wi-Fi, then select Connect again.", details]] :
        busy ? @[@3, @"Checking that the adapter answers…"] : @[@0, @"Select Connect. MacStream checks that the adapter answers."],
        self.previewProfile ? @[@0, [NSString stringWithFormat:@"Previewing %@. This choice won't carry over when you connect.", ProfileTitle(self.previewProfile)]] :
        !connected ? @[@0, @"Toyota · Standard OBD-II checks the powertrain. Use File > Select Vehicle to preview other profiles."] :
        [self.state[@"Demo"] boolValue] ? @[@1, @"Demo uses the 2023 Toyota Tundra profile."] :
        vin.length ? @[@1, [NSString stringWithFormat:@"VIN %@ · %@. Change the profile with File > Select Vehicle.", vin, ProfileTitle([self vehicleProfile])]] :
        kwp ? @[@0, @"K-line ECUs don't report a VIN. File > Select Vehicle sets the profile for this connection only."] :
        @[@(busy ? 3 : 0), @"Read the VIN with the ignition on to save a profile. Without a VIN, choose one for this connection in File > Select Vehicle."],
    ];
    NSArray *symbols = @[@"circle", @"checkmark.circle.fill", @"exclamationmark.circle.fill", @"ellipsis.circle"];
    NSArray *colors = @[NSColor.tertiaryLabelColor, NSColor.systemGreenColor, NSColor.systemOrangeColor, NSColor.secondaryLabelColor];
    NSArray *names = @[@"To do", @"Done", @"Needs attention", @"In progress"];
    [steps enumerateObjectsUsingBlock:^(NSArray *step, NSUInteger i, BOOL *stop) {
        NSInteger state = [step[0] integerValue];
        self.assistantIcons[i].image = [NSImage imageWithSystemSymbolName:symbols[state] accessibilityDescription:names[state]];
        self.assistantIcons[i].contentTintColor = colors[state];
        self.assistantSteps[i].stringValue = step[1];
    }];
    self.assistantReadVIN.hidden = !connected || vin.length || kwp || [self.state[@"Demo"] boolValue];
    self.assistantReadVIN.enabled = [self canChangeVehicle];
}

- (void)closeAssistant:(id)sender {
    [NSUserDefaults.standardUserDefaults setBool:YES forKey:@"AssistantDone"];
    [self updateOverview];
}

- (void)showAssistant:(id)sender {
    [NSUserDefaults.standardUserDefaults setBool:NO forKey:@"AssistantDone"];
    [self showPage:0];
}

- (void)render {
    [self observeVehicle];
    if ([self applyVehicleProfile]) return;
    NSInteger tab = self.tab;
    BOOL connected = [self.state[@"Connected"] boolValue], busy = [self.state[@"Busy"] boolValue];
    if (self.vehicleSheet) [self updateVehicleSheet];
    NSString *status = String(self.state[@"Status"]);
    if ([self.state[@"Demo"] boolValue]) {
        if (connected) status = @"Demo session";
        else if (Items(self.state[@"Modules"]).count) status = @"Disconnected · Demo results";
    }
    self.status.stringValue = status;
    self.status.textColor = connected ? NSColor.systemGreenColor : NSColor.secondaryLabelColor;
    NSMutableArray *detail = [NSMutableArray new];
    if (connected && String(self.state[@"Adapter"]).length) [detail addObject:String(self.state[@"Adapter"])];
    if (String(self.state[@"VIN"]).length) [detail addObject:[@"VIN " stringByAppendingString:String(self.state[@"VIN"])]];
    if (connected && String(self.state[@"Voltage"]).length) [detail addObject:String(self.state[@"Voltage"])];
    self.statusDetail.stringValue = [detail componentsJoinedByString:@"  ·  "];
    self.busyIndicator.hidden = !busy;
    if (busy) [self.busyIndicator startAnimation:nil];
    else [self.busyIndicator stopAnimation:nil];
    self.demoButton.title = connected ? @"Disconnect" : @"Try Demo";
    self.demoButton.enabled = !busy;
    [self noteLiveSample];
    [self updateOverview];
    if (tab == 4) return;
    if (tab != self.previousTab) {
        [self.page removeFromSuperview];
        self.previousTab = tab;
        if (tab == 0) {
            self.page = [NSView new];
            self.overview.translatesAutoresizingMaskIntoConstraints = NO;
            [self.page addSubview:self.overview];
            [NSLayoutConstraint activateConstraints:@[
                [self.overview.topAnchor constraintEqualToAnchor:self.page.topAnchor],
                [self.overview.leadingAnchor constraintEqualToAnchor:self.page.leadingAnchor],
                [self.overview.trailingAnchor constraintEqualToAnchor:self.page.trailingAnchor],
            ]];
            Fill(self.host, self.page, 0, 0);
        } else if (tab == 3) {
            [self buildTundraPage];
        } else if (tab == 5) {
            [self buildSavedPage];
        } else if (tab == 6) {
            [self buildUtilitiesPage];
        } else {
            [self buildDataPage:tab == 1];
        }
    }
    if (tab == 0) return;
    if (tab == 5) {
        [self updateSavedPage];
        return;
    }
    if (tab == 6) {
        [self updateUtilitiesPage];
        return;
    }
    if (tab == 3) {
        [self updateTundraPage];
        return;
    }
    if (tab == 2) [self updateSignals];
    if (!self.scroll.documentView || tab == 1 || !self.frozenSignals) [self renderRows:tab == 1];
}

- (void)renderRows:(BOOL)codes {
    NSRect oldBounds = self.scroll.contentView.bounds;
    self.rows = Stack(NSUserInterfaceLayoutOrientationVertical, 9, @[]);
    if (codes) [self insertModules];
    else [self insertSignals];
    [self.host layoutSubtreeIfNeeded];
    SetDocument(self.scroll, self.rows);
    NSRect bounded = [self.scroll.contentView constrainBoundsRect:oldBounds];
    [self.scroll.contentView scrollToPoint:bounded.origin];
    [self.scroll reflectScrolledClipView:self.scroll.contentView];
}

- (void)insertModules {
    NSArray *modules = Items(self.state[@"Modules"]);
    BOOL busy = [self.state[@"Busy"] boolValue];
    BOOL connected = [self.state[@"Connected"] boolValue];
    self.scan.enabled = connected && !busy;
    self.scan.title = busy ? @"Working…" : [[self vehicleProfile] isEqualToString:@"standard"] ? @"Scan Powertrain" : @"Scan Modules";
    self.codesShare.enabled = [self savedFile:@"scan"] && !busy;
    self.clearCodes.enabled = connected && !busy && [self clearGroups].count;
    NSArray *cleared = Items(self.state[@"ClearResults"]);
    if (cleared.count) {
        NSStackView *content = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[CardTitle(@"Clear codes")]);
        for (NSDictionary *result in cleared) {
            NSString *text = String(result[@"Result"]);
            BOOL ok = [text isEqualToString:@"Cleared"];
            NSTextField *name = Label([NSString stringWithFormat:@"%@  ·  %@", String(result[@"Module"]), String(result[@"Address"])], 13, NSFontWeightRegular, NSColor.labelColor);
            NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 10, @[name, Spacer(), ChipCell(ok ? @"CLEARED" : @"NOT CLEARED", 110)]);
            FullWidth(content, line);
            if (!ok) FullWidth(content, Note([text stringByReplacingOccurrencesOfString:@"Not cleared: " withString:@""]));
        }
        FullWidth(content, Note(@"The list below is the scan MacStream ran right after clearing. A code that came back means its fault is still present."));
        FullWidth(self.rows, Card(content));
    }
    if (modules.count == 0) {
        NSString *hint = @"Connect an adapter or start a demo, then scan for trouble codes.";
        if (busy) hint = @"Waiting for diagnostic responses…";
        else if (connected) hint = [NSString stringWithFormat:@"Select %@ to read trouble codes.", self.scan.title];
        FullWidth(self.rows, Card(Note(hint)));
    }
    for (NSDictionary *module in modules) {
        NSStackView *content = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
        NSString *name = String(module[@"Name"]);
        NSString *detail = [NSString stringWithFormat:@"%@  ·  %@", module[@"Address"], module[@"Result"]];
        FullWidth(content, Stack(NSUserInterfaceLayoutOrientationHorizontal, 10, @[
            Label(name, 14, NSFontWeightSemibold, NSColor.labelColor), Spacer(), Note(detail)
        ]));
        for (NSDictionary *code in Items(module[@"Codes"])) {
            NSTextField *name = Label(String(code[@"Code"]), 14, NSFontWeightBold, NSColor.labelColor);
            name.font = [NSFont monospacedSystemFontOfSize:14 weight:NSFontWeightBold];
            FullWidth(content, Stack(NSUserInterfaceLayoutOrientationHorizontal, 10, @[name, Note(String(code[@"Status"]))]));
            NSString *detail = String(code[@"Detail"]);
            if (detail.length) FullWidth(content, Note(detail));
            NSArray *frame = Items(code[@"FreezeFrame"]);
            if (frame.count) {
                NSTextField *lines = Note([@"Freeze frame\n" stringByAppendingString:[frame componentsJoinedByString:@"\n"]]);
                lines.font = [NSFont monospacedSystemFontOfSize:11 weight:NSFontWeightRegular];
                FullWidth(content, lines);
            }
        }
        FullWidth(self.rows, Card(content));
    }
}

- (NSString *)liveItemsKey {
    NSString *vin = String(self.state[@"VIN"]);
    return [@"LiveHiddenItems." stringByAppendingString:vin.length ? vin : @"Unknown vehicle"];
}

// Readings the user turned off in Items. Stored as hidden names so readings a new ECU advertises start out shown.
- (NSArray<NSString *> *)hiddenLiveItems {
    return [NSUserDefaults.standardUserDefaults stringArrayForKey:[self liveItemsKey]] ?: @[];
}

- (void)toggleLiveItem:(NSMenuItem *)item {
    NSMutableArray *hidden = [[self hiddenLiveItems] mutableCopy];
    if ([hidden containsObject:item.title]) [hidden removeObject:item.title];
    else [hidden addObject:item.title];
    [NSUserDefaults.standardUserDefaults setObject:hidden forKey:[self liveItemsKey]];
    [self renderRows:NO];
}

- (void)liveModeChanged:(id)sender {
    [NSUserDefaults.standardUserDefaults setInteger:self.liveMode.selectedSegment forKey:@"LiveMode"];
    [self renderRows:NO];
}

- (void)toggleFreeze:(id)sender {
    BOOL freeze = !self.frozenSignals;
    self.frozenSignals = freeze ? Items(self.state[@"Signals"]) : nil;
    self.frozenTimes = freeze ? [self.sampleTimes copy] : nil;
    [self render];
}

// Called on every state update, on any page, so timing and recording keep up while Live Data is out of view.
- (void)noteLiveSample {
    NSInteger samples = [self.state[@"Samples"] integerValue];
    if (samples == self.lastSample) return;
    if (!self.sampleTimes) self.sampleTimes = [NSMutableArray new];
    BOOL restarted = samples < self.lastSample;
    self.lastSample = samples;
    if (restarted) {
        // A new session restarts the count with a different set of readings.
        [self.sampleTimes removeAllObjects];
        self.frozenSignals = nil;
        self.frozenTimes = nil;
        [self stopRecording];
    }
    if (!samples) return;
    [self.sampleTimes addObject:NSDate.date];
    if (self.sampleTimes.count > 60) [self.sampleTimes removeObjectAtIndex:0];
    if (!self.recordHandle) return;
    NSMutableArray *fields = [NSMutableArray arrayWithObject:[self recordTime:self.sampleTimes.lastObject]];
    for (NSDictionary *signal in DisplaySignals(Items(self.state[@"Signals"])))
        [fields addObject:Items(signal[@"History"]).count ? String(signal[@"Reading"]) : @""];
    [self writeRecordLine:fields];
}

- (NSString *)recordTime:(NSDate *)date {
    NSISO8601DateFormatter *format = [NSISO8601DateFormatter new];
    format.formatOptions = NSISO8601DateFormatWithInternetDateTime | NSISO8601DateFormatWithFractionalSeconds;
    format.timeZone = NSTimeZone.localTimeZone;
    return [format stringFromDate:date];
}

- (void)writeRecordLine:(NSArray<NSString *> *)fields {
    NSMutableArray *quoted = [NSMutableArray new];
    for (NSString *field in fields)
        [quoted addObject:[field rangeOfCharacterFromSet:[NSCharacterSet characterSetWithCharactersInString:@",\"\n"]].location == NSNotFound
            ? field : [NSString stringWithFormat:@"\"%@\"", [field stringByReplacingOccurrencesOfString:@"\"" withString:@"\"\""]]];
    NSData *line = [[[quoted componentsJoinedByString:@","] stringByAppendingString:@"\n"] dataUsingEncoding:NSUTF8StringEncoding];
    NSError *error = nil;
    if ([self.recordHandle writeData:line error:&error]) return;
    [self stopRecording];
    [[NSAlert alertWithError:error] beginSheetModalForWindow:self.window completionHandler:nil];
}

- (void)stopRecording {
    if (!self.recordHandle) return;
    [self.recordHandle closeAndReturnError:NULL];
    self.recordHandle = nil;
    self.recordName = nil;
}

- (void)toggleRecord:(id)sender {
    if (self.recordHandle) {
        [self stopRecording];
        [self render];
        return;
    }
    NSUserDefaults *settings = NSUserDefaults.standardUserDefaults;
    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.canChooseDirectories = YES;
    panel.canChooseFiles = NO;
    panel.canCreateDirectories = YES;
    panel.prompt = @"Record Here";
    panel.message = @"Choose a folder for the Live Data CSV file.";
    NSString *folder = [settings stringForKey:@"LiveRecordFolder"];
    if (folder) panel.directoryURL = [NSURL fileURLWithPath:folder];
    [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response) {
        if (response != NSModalResponseOK) return;
        [settings setObject:panel.URL.path forKey:@"LiveRecordFolder"];
        NSDateFormatter *stamp = [NSDateFormatter new];
        stamp.dateFormat = @"yyyy-MM-dd HH.mm.ss";
        NSString *vin = String(self.state[@"VIN"]);
        NSString *name = [NSString stringWithFormat:@"MacStream Live Data %@ %@.csv", vin.length ? vin : @"vehicle", [stamp stringFromDate:NSDate.date]];
        NSURL *url = [panel.URL URLByAppendingPathComponent:name];
        NSError *error = nil;
        // Never overwrite: a name collision means the same second, so the user can simply try again.
        if (![NSData.data writeToURL:url options:NSDataWritingWithoutOverwriting error:&error] ||
            !(self.recordHandle = [NSFileHandle fileHandleForWritingToURL:url error:&error])) {
            [[NSAlert alertWithError:error] beginSheetModalForWindow:self.window completionHandler:nil];
            return;
        }
        self.recordName = name;
        NSMutableArray *header = [NSMutableArray arrayWithObject:@"Time"];
        for (NSDictionary *signal in DisplaySignals(Items(self.state[@"Signals"])))
            [header addObject:[NSString stringWithFormat:@"%@ (%@)", signal[@"Name"], signal[@"Unit"]]];
        [self writeRecordLine:header];
        [self render];
    }];
}

- (void)insertSignals {
    NSArray *signals = DisplaySignals(self.frozenSignals ?: Items(self.state[@"Signals"]));
    NSArray *names = [signals valueForKey:@"Name"];
    NSArray *hidden = [self hiddenLiveItems];
    if (![names isEqualToArray:self.liveItemNames]) {
        self.liveItemNames = names;
        while (self.liveItems.numberOfItems > 1) [self.liveItems removeItemAtIndex:1];
        for (NSString *name in names) [self.liveItems.menu addItemWithTitle:name action:@selector(toggleLiveItem:) keyEquivalent:@""].target = self;
    }
    for (NSMenuItem *item in self.liveItems.itemArray)
        if (item.action) item.state = [hidden containsObject:item.title] ? NSControlStateValueOff : NSControlStateValueOn;
    if (signals.count == 0) {
        FullWidth(self.rows, Card(Note([self.state[@"Connected"] boolValue] ? @"Waiting for an ECU that advertises supported live data."
            : @"Connect an adapter or use Try Demo, then select Start Live Data to graph engine speed, vehicle speed, temperatures, "
               "load, throttle, fuel level and module voltage, as far as the ECU supports them.")));
        return;
    }
    NSMutableArray *shown = [NSMutableArray new];
    for (NSDictionary *signal in signals) if (![hidden containsObject:signal[@"Name"]]) [shown addObject:signal];
    if (!shown.count) {
        FullWidth(self.rows, Card(Note(@"Every reading is turned off. Choose readings from Items.")));
        return;
    }
    NSString *(^value)(NSDictionary *) = ^NSString *(NSDictionary *signal) {
        return Items(signal[@"History"]).count ? [NSString stringWithFormat:@"%@ %@", signal[@"Reading"], signal[@"Unit"]] : String(signal[@"Reading"]);
    };
    NSStackView *content = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    if (self.liveMode.selectedSegment == 0) {
        NSArray *plotted = [shown subarrayWithRange:NSMakeRange(0, MIN(shown.count, SeriesColors().count))];
        NSArray<NSDate *> *times = self.frozenTimes ?: self.sampleTimes;
        NSMutableArray *ages = [NSMutableArray new];
        for (NSDate *time in times) [ages addObject:@([times.lastObject timeIntervalSinceDate:time])];
        Plot *plot = [Plot new];
        NSMutableArray *series = [NSMutableArray new];
        for (NSDictionary *signal in plotted) [series addObject:Items(signal[@"History"])];
        plot.series = series;
        plot.ages = ages;
        [plot.heightAnchor constraintEqualToConstant:230].active = YES;
        FullWidth(content, plot);
        [plotted enumerateObjectsUsingBlock:^(NSDictionary *signal, NSUInteger index, BOOL *stop) {
            NSBox *swatch = [NSBox new];
            swatch.boxType = NSBoxCustom;
            swatch.borderWidth = 0;
            swatch.cornerRadius = 2;
            swatch.fillColor = SeriesColors()[index];
            [swatch.widthAnchor constraintEqualToConstant:12].active = YES;
            [swatch.heightAnchor constraintEqualToConstant:4].active = YES;
            NSArray<NSNumber *> *stats = SeriesStats(Items(signal[@"History"]));
            NSString *range = stats ? [NSString stringWithFormat:@"min %@ · max %@ · avg %@",
                Reading(stats[0].doubleValue), Reading(stats[1].doubleValue), Reading(stats[2].doubleValue)] : @"";
            NSTextField *current = Label(value(signal), 13, NSFontWeightMedium, NSColor.labelColor);
            current.font = [NSFont monospacedDigitSystemFontOfSize:13 weight:NSFontWeightMedium];
            NSTextField *summary = Label(range, 12, NSFontWeightRegular, NSColor.secondaryLabelColor);
            summary.font = [NSFont monospacedDigitSystemFontOfSize:12 weight:NSFontWeightRegular];
            FullWidth(content, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
                swatch, Label(String(signal[@"Name"]), 13, NSFontWeightRegular, NSColor.labelColor), Spacer(), summary, current
            ]));
        }];
        NSString *note = @"Each line is scaled to its own range. Min, max and average cover the window shown.";
        if (shown.count > plotted.count) note = [NSString stringWithFormat:@"The graph shows the first %lu items. Table lists all %lu. %@",
            (unsigned long)plotted.count, (unsigned long)shown.count, note];
        FullWidth(content, Note(note));
    } else {
        FullWidth(content, Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[
            Label(@"Item", 11, NSFontWeightSemibold, NSColor.secondaryLabelColor), Spacer(),
            ValueCell(@"Value", 120, YES), ValueCell(@"Min", 80, YES), ValueCell(@"Max", 80, YES), ValueCell(@"Average", 80, YES)
        ]));
        for (NSDictionary *signal in shown) {
            NSArray<NSNumber *> *stats = SeriesStats(Items(signal[@"History"]));
            NSString *(^stat)(NSUInteger) = ^NSString *(NSUInteger i) { return stats ? Reading(stats[i].doubleValue) : @"—"; };
            NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[
                Label(String(signal[@"Name"]), 13, NSFontWeightRegular, NSColor.labelColor), Spacer(),
                ValueCell(value(signal), 120, NO), ValueCell(stat(0), 80, NO), ValueCell(stat(1), 80, NO), ValueCell(stat(2), 80, NO)
            ]);
            [line.heightAnchor constraintEqualToConstant:24].active = YES;
            FullWidth(content, line);
        }
        FullWidth(content, Note(@"Min, max and average cover the last 60 samples, or the frozen window."));
    }
    FullWidth(self.rows, Card(content));
    [self insertFuel];
}

- (void)startFuelTrip:(id)sender { [self send:@"fuel-trip"]; }

// Techstream's Fuel Consumption monitor for the Tundra; it needs the engine's injection volume, so WiCAN or Demo only.
- (void)insertFuel {
    NSDictionary *state = self.state;
    if (!self.tundraShown || ![state[@"Connected"] boolValue] ||
        !([state[@"WiCAN"] boolValue] || [state[@"Demo"] boolValue])) return;
    NSDictionary *fuel = Fields(state[@"Fuel"]);
    NSButton *start = [NSButton buttonWithTitle:fuel.count ? @"Reset Trip" : @"Start Trip" target:self action:@selector(startFuelTrip:)];
    start.enabled = ![state[@"Busy"] boolValue];
    NSStackView *card = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    FullWidth(card, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[CardTitle(@"Fuel"), Spacer(), start]));
    NSString *(^both)(NSString *, NSString *) = ^NSString *(NSString *imperial, NSString *metric) {
        return [NSString stringWithFormat:@"%@ · %@", imperial, metric];
    };
    NSMutableArray *rows = [NSMutableArray array];
    for (NSDictionary *signal in Items(state[@"Signals"])) {
        NSNumber *level = [Items(signal[@"History"]) lastObject];
        if (![String(signal[@"Name"]) isEqualToString:@"Fuel level"] || !level) continue;
        double gallons = 32.2 * level.doubleValue / 100; // Toyota's 2023 Tundra Limited tank
        [rows addObject:@[@"Fuel level", [NSString stringWithFormat:@"%.0f%%", level.doubleValue]]];
        [rows addObject:@[@"Fuel left", both([NSString stringWithFormat:@"%.1f gal", gallons],
                                             [NSString stringWithFormat:@"%.1f L", gallons * 3.785411784])]];
    }
    double km = [fuel[@"Km"] doubleValue], litres = [fuel[@"Litres"] doubleValue], seconds = [fuel[@"Seconds"] doubleValue];
    NSString *(^economy)(double, double) = ^NSString *(double k, double l) {
        if (l <= 0) return @"—";
        return both([NSString stringWithFormat:@"%.1f mpg", k / l * 2.352145833], [NSString stringWithFormat:@"%.1f km/L", k / l]);
    };
    long whole = (long)seconds;
    if (fuel.count) [rows addObjectsFromArray:@[
        @[@"Current economy", economy([fuel[@"IntervalKm"] doubleValue], [fuel[@"IntervalLitres"] doubleValue])],
        @[@"Trip average", economy(km, litres)],
        @[@"Distance", both([NSString stringWithFormat:@"%.2f mi", km / 1.609344], [NSString stringWithFormat:@"%.2f km", km])],
        @[@"Fuel used", both([NSString stringWithFormat:@"%.3f gal", litres / 3.785411784], [NSString stringWithFormat:@"%.3f L", litres])],
        @[@"Average speed", seconds > 0 ? both([NSString stringWithFormat:@"%.0f mph", km / 1.609344 / seconds * 3600],
                                               [NSString stringWithFormat:@"%.0f km/h", km / seconds * 3600]) : @"—"],
        @[@"Time stopped", seconds > 0 ? [NSString stringWithFormat:@"%.0f%%", [fuel[@"StoppedSeconds"] doubleValue] / seconds * 100] : @"—"],
        @[@"Trip time", [NSString stringWithFormat:@"%ld:%02ld:%02ld", whole / 3600, whole / 60 % 60, whole % 60]],
        @[@"Injection volume, cylinder 1", [NSString stringWithFormat:@"%.3f ml", [fuel[@"Injection"] doubleValue]]],
    ]];
    for (NSArray *row in rows) {
        NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[
            Label(row[0], 13, NSFontWeightRegular, NSColor.labelColor), Spacer(), ValueCell(row[1], 220, NO)]);
        [line.heightAnchor constraintEqualToConstant:22].active = YES;
        FullWidth(card, line);
    }
    NSString *error = String(fuel[@"Error"]);
    if (error.length) FullWidth(card, Note(error));
    FullWidth(card, Note(fuel.count ? @"Counts only while Live Data runs. Injection volume is the fuel for 10 injections in cylinder 1, "
                                       "multiplied over the six cylinders. Not yet checked against a fill-up or Techstream on this truck."
                                    : @"Select Start Trip to work out fuel economy while Live Data runs, from engine speed, vehicle speed and "
                                       "the engine's injection volume, the way Techstream's Fuel Consumption monitor does."));
    if (rows.count && [rows[0][0] isEqualToString:@"Fuel level"])
        FullWidth(card, Note(@"Fuel left is the engine ECU's fuel level times the 32.2-gallon tank Toyota lists for the 2023 Limited."));
    FullWidth(self.rows, Card(card));
}

- (void)updateSignals {
    NSArray *signals = Items(self.state[@"Signals"]);
    self.live.title = [self.state[@"Live"] boolValue] ? @"Pause Live Data" : @"Start Live Data";
    self.live.enabled = [self.state[@"Connected"] boolValue] && ![self.state[@"Busy"] boolValue] &&
        (signals.count > 0 || [self.state[@"WiCAN"] boolValue]);
    self.liveFreeze.title = self.frozenSignals ? @"Resume" : @"Freeze";
    self.liveFreeze.enabled = self.frozenSignals || self.sampleTimes.count;
    self.liveRecord.title = self.recordHandle ? @"Stop Recording" : @"Record…";
    self.liveRecord.enabled = self.recordHandle || signals.count;
    NSString *error = String(self.state[@"LiveError"]);
    NSDateFormatter *clock = [NSDateFormatter new];
    clock.dateFormat = @"HH:mm:ss";
    NSString *hint = error.length ? error : @"Live readings use the PIDs advertised by the connected powertrain ECU.";
    if (self.frozenSignals) hint = [NSString stringWithFormat:@"Frozen at %@. Sampling continues; Resume shows the latest readings.",
        self.frozenTimes.count ? [clock stringFromDate:self.frozenTimes.lastObject] : @"the last sample"];
    if (self.recordName) hint = [hint stringByAppendingFormat:@" Recording to %@.", self.recordName];
    self.liveHint.stringValue = hint;
}
@end

void app_update(const char *state) {
    @autoreleasepool {
        NSData *data = [NSData dataWithBytes:state length:strlen(state)];
        NSDictionary *value = [NSJSONSerialization JSONObjectWithData:data options:0 error:NULL];
        if (!value) return;
        dispatch_async(dispatch_get_main_queue(), ^{
            dashboard.state = value;
            [dashboard render];
        });
    }
}

void app_finish(void) {
    dispatch_async(dispatch_get_main_queue(), ^{ [NSApp replyToApplicationShouldTerminate:YES]; });
}

void app_run(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        dashboard = [Dashboard new];
        NSApp.delegate = dashboard;
        [NSApp run];
    }
}
