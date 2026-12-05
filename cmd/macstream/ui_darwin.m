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
    if ([@[@"PASS", @"OK", @"READ OK", @"CLOSED", @"LOCKED", @"VERIFIED"] containsObject:value]) color = NSColor.systemGreenColor;
    if ([@[@"OPEN", @"UNLOCKED", @"PROBE", @"READ PROBE", @"PARTIAL", @"SEGMENTED"] containsObject:value] ||
        [value hasPrefix:@"NRC "]) color = NSColor.systemOrangeColor;
    if ([@[@"ON", @"DEMO"] containsObject:value]) color = NSColor.controlAccentColor;
    if ([value isEqualToString:@"FAIL"]) color = NSColor.systemRedColor;
    NSTextField *text = Label(value, 11, NSFontWeightSemibold, color);
    text.font = [NSFont monospacedSystemFontOfSize:11 weight:NSFontWeightSemibold];
    NSBox *box = [NSBox new];
    box.boxType = NSBoxCustom;
    box.cornerRadius = 5;
    box.borderWidth = 0;
    box.fillColor = [color colorWithAlphaComponent:0.12];
    Fill(box.contentView, text, 3, 7);
    return box;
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

@interface ScrollDocument : NSView
@end

@implementation ScrollDocument
- (BOOL)isFlipped { return YES; }
@end

@interface Plot : NSView
@property NSArray<NSNumber *> *values;
@end

@implementation Plot
- (void)drawRect:(NSRect)dirtyRect {
    [super drawRect:dirtyRect];
    NSRect plot = NSInsetRect(self.bounds, 4, 6);
    [NSColor.separatorColor setStroke];
    [NSBezierPath strokeLineFromPoint:NSMakePoint(NSMinX(plot), NSMinY(plot))
                            toPoint:NSMakePoint(NSMaxX(plot), NSMinY(plot))];
    if (self.values.count == 0) return;
    double minimum = self.values[0].doubleValue;
    double maximum = minimum;
    for (NSNumber *value in self.values) {
        minimum = MIN(minimum, value.doubleValue);
        maximum = MAX(maximum, value.doubleValue);
    }
    NSBezierPath *line = [NSBezierPath bezierPath];
    line.lineWidth = 2;
    line.lineJoinStyle = NSLineJoinStyleRound;
    CGFloat dx = plot.size.width / 59.0;
    for (NSUInteger i = 0; i < self.values.count; i++) {
        double ratio = maximum == minimum ? 0.5 : (self.values[i].doubleValue - minimum) / (maximum - minimum);
        NSPoint point = NSMakePoint(NSMaxX(plot) - dx * (self.values.count - i - 1), NSMinY(plot) + ratio * plot.size.height);
        if (i == 0) [line moveToPoint:point];
        else [line lineToPoint:point];
        if (self.values.count == 1) {
            [NSColor.controlAccentColor setFill];
            [[NSBezierPath bezierPathWithOvalInRect:NSMakeRect(point.x - 2, point.y - 2, 4, 4)] fill];
        }
    }
    [NSColor.controlAccentColor setStroke];
    [line stroke];
}
@end

@interface Dashboard : NSObject <NSApplicationDelegate, NSSearchFieldDelegate>
@property NSWindow *window;
@property NSDictionary *state;
@property NSSegmentedControl *tabs;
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
@property NSSegmentedControl *tundraTabs;
@property NSArray<NSView *> *tundraSections;
@property NSTextField *tundraSession;
@property NSSearchField *catalogSearch;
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
@property NSArray<NSButton *> *settingButtons;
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
@property NSStackView *lampState;
@property NSTextField *demoLampResult;
@property NSSlider *demoBlower;
@property NSTextField *blowerLevel;
@property NSTextField *blowerHint;
@property NSButton *evidenceRead;
@property NSButton *evidenceCopy;
@property NSTextField *evidenceSummary;
@property NSStackView *evidenceRows;
@property NSArray *renderedEvidence;
@property NSString *evidenceHint;
@property NSButton *signalMapRead;
@property NSButton *signalMapCopy;
@property NSButton *signalMapChangedOnly;
@property NSTextField *signalMapSummary;
@property NSScrollView *signalMapScroll;
@property NSArray *renderedSignalMap;
@property NSString *signalMapHint;
@property NSButton *reportButton;
@property NSScrollView *scroll;
@property NSStackView *rows;
@property NSInteger previousTab;
@end

static Dashboard *dashboard;

@implementation Dashboard
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    self.state = @{ @"Status": @"Disconnected" };
    self.previousTab = -1;
    NSMenu *menuBar = [NSMenu new];
    NSMenuItem *appMenuItem = [NSMenuItem new];
    [menuBar addItem:appMenuItem];
    appMenuItem.submenu = [[NSMenu alloc] initWithTitle:@"MacStream"];
    [appMenuItem.submenu addItemWithTitle:@"Quit MacStream" action:@selector(terminate:) keyEquivalent:@"q"];
    NSMenuItem *edit = [NSMenuItem new];
    [menuBar addItem:edit];
    edit.submenu = [[NSMenu alloc] initWithTitle:@"Edit"];
    [edit.submenu addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
    [edit.submenu addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
    [edit.submenu addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
    [edit.submenu addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
    NSApp.mainMenu = menuBar;

    self.window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 940, 690)
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
        backing:NSBackingStoreBuffered defer:NO];
    self.window.title = @"MacStream";
    self.window.contentMinSize = NSMakeSize(720, 570);
    self.window.titlebarAppearsTransparent = YES;
    [self.window center];

    NSTextField *title = Label(@"MacStream", 32, NSFontWeightBold, NSColor.labelColor);
    self.status = Label(@"Disconnected", 13, NSFontWeightSemibold, NSColor.secondaryLabelColor);
    self.demoButton = [NSButton buttonWithTitle:@"Try Demo" target:self action:@selector(demoOrDisconnect:)];
    NSStackView *brand = Stack(NSUserInterfaceLayoutOrientationVertical, 3, @[
        title, Note(@"Toyota vehicle diagnostics")
    ]);
    NSStackView *header = Stack(NSUserInterfaceLayoutOrientationHorizontal, 14, @[brand, Spacer(), self.status, self.demoButton]);
    self.tabs = [NSSegmentedControl segmentedControlWithLabels:@[@"Overview", @"Trouble Codes", @"Live Data", @"Tundra"]
        trackingMode:NSSegmentSwitchTrackingSelectOne target:self action:@selector(tabChanged:)];
    self.tabs.segmentStyle = NSSegmentStyleRounded;
    self.tabs.selectedSegment = 0;
    self.host = [NSView new];
    NSBox *separator = [NSBox new];
    separator.boxType = NSBoxSeparator;
    NSStackView *root = Stack(NSUserInterfaceLayoutOrientationVertical, 17, @[]);
    FullWidth(root, header);
    [root addArrangedSubview:self.tabs];
    FullWidth(root, separator);
    FullWidth(root, self.host);
    Fill(self.window.contentView, root, 23, 30);
    [self buildOverview];
    [self render];
    [self.window makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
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
    NSStackView *form = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[
        Label(@"Vehicle interface", 18, NSFontWeightSemibold, NSColor.labelColor), self.driver
    ]);
    FullWidth(form, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[self.path, self.choose]));
    FullWidth(form, self.kwpFields);
    FullWidth(form, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[Spacer(), self.connect]));
    self.overview = Stack(NSUserInterfaceLayoutOrientationVertical, 15, @[]);
    FullWidth(self.overview, Card(Stack(NSUserInterfaceLayoutOrientationVertical, 7, @[
        Label(@"Vehicle session", 18, NSFontWeightSemibold, NSColor.labelColor), self.adapterInfo, self.vehicleInfo,
    ])));
    FullWidth(self.overview, Card(form));
    FullWidth(self.overview, self.details);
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
- (void)copyControlEvidence:(id)sender {
    NSMutableString *report = [NSMutableString stringWithFormat:@"MacStream · Main Body read evidence\n%@\n%@\n",
        String(self.state[@"Adapter"]), String(self.state[@"EvidenceTime"])];
    NSString *previous = String(self.state[@"EvidencePreviousTime"]);
    if (previous.length) [report appendFormat:@"Compared with %@\n", previous];
    for (NSDictionary *row in Items(self.state[@"Evidence"])) {
        [report appendFormat:@"\n%@\t%@\t%@", String(row[@"Name"]), String(row[@"Status"]), String(row[@"Detail"])];
        NSString *change = String(row[@"Change"]);
        if (change.length) [report appendFormat:@"\t%@", change];
    }
    [NSPasteboard.generalPasteboard clearContents];
    [NSPasteboard.generalPasteboard setString:report forType:NSPasteboardTypeString];
    self.evidenceCopy.title = @"Copied";
}
- (void)readSignalMap:(id)sender { [self send:@"read-signals"]; }
- (void)signalMapFilterChanged:(id)sender {
    self.renderedSignalMap = nil;
    [self updateTundraPage];
}
- (void)copySignalMap:(id)sender {
    NSMutableString *report = [NSMutableString stringWithFormat:@"MacStream · Tundra signal map\n%@\n%@\n",
        String(self.state[@"Adapter"]), String(self.state[@"SignalMapTime"])];
    NSString *previous = String(self.state[@"SignalMapPreviousTime"]);
    if (previous.length) [report appendFormat:@"Compared with %@\n", previous];
    for (NSDictionary *row in Items(self.state[@"SignalMap"])) {
        [report appendFormat:@"\n%@\t%@\t%@", String(row[@"Name"]), String(row[@"Status"]), String(row[@"Detail"])];
        NSString *change = String(row[@"Change"]);
        if (change.length) [report appendFormat:@"\t%@", change];
    }
    [NSPasteboard.generalPasteboard clearContents];
    [NSPasteboard.generalPasteboard setString:report forType:NSPasteboardTypeString];
    self.signalMapCopy.title = @"Copied";
}
- (void)demoLampTest:(id)sender {
    [self send:[self.state[@"DemoLampRunning"] boolValue] ? @"demo-lamp-stop" : @"demo-lamp-start"];
}
- (void)changeDemoBlower:(NSSlider *)sender {
    NSInteger level = (NSInteger)(sender.doubleValue + 0.5);
    sender.integerValue = level;
    NSString *value = [NSString stringWithFormat:@"%ld", (long)level];
    macstream_action("demo-blower", "", "", "", (char *)value.UTF8String);
}
- (void)tabChanged:(id)sender { [self render]; }

- (void)copyReport:(id)sender {
    NSMutableString *report = [NSMutableString stringWithFormat:@"MacStream diagnostic report\n%@\n%@\nVIN: %@\nScanned: %@\n",
        [self.state[@"Demo"] boolValue] ? @"Simulated data" : @"Vehicle data",
        String(self.state[@"Adapter"]), String(self.state[@"VIN"]), String(self.state[@"ScanTime"])];
    for (NSDictionary *module in Items(self.state[@"Modules"])) {
        [report appendFormat:@"\n%@ (%@) — %@\n", module[@"Name"], module[@"Address"], module[@"Result"]];
        for (NSDictionary *code in Items(module[@"Codes"])) [report appendFormat:@"  %@\t%@\n", code[@"Code"], code[@"Status"]];
    }
    [NSPasteboard.generalPasteboard clearContents];
    [NSPasteboard.generalPasteboard setString:report forType:NSPasteboardTypeString];
    self.reportButton.title = @"Copied";
}

- (void)updateOverview {
    BOOL connected = [self.state[@"Connected"] boolValue];
    BOOL enabled = !connected && ![self.state[@"Busy"] boolValue];
    self.driver.enabled = self.path.enabled = self.port.enabled = self.address.enabled = self.choose.enabled = self.connect.enabled = enabled;
    self.adapterInfo.stringValue = connected ? String(self.state[@"Adapter"]) : @"No adapter connected";
    NSString *vin = String(self.state[@"VIN"]);
    NSString *vinLabel = connected ? @"VIN  " : @"Last VIN  ";
    self.vehicleInfo.stringValue = vin.length ? [vinLabel stringByAppendingString:vin] : @"VIN unavailable";
    NSString *details = String(self.state[@"Details"]);
    if (details.length == 0) {
        NSString *driver = self.driver.selectedItem.representedObject;
        if ([driver isEqualToString:@"wican"]) {
            details = @"Use your WiCAN Pro v6 local address over Wi-Fi or USB. Connect checks the adapter. Scan Modules and Start Live Data read the truck.";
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
    self.reportButton = [NSButton buttonWithTitle:@"Copy Report" target:self action:@selector(copyReport:)];
    self.live = [NSButton buttonWithTitle:@"Start Live Data" target:self action:@selector(toggleLive:)];
    NSTextField *title = Label(codes ? @"Module scan" : @"Powertrain signals", 22, NSFontWeightSemibold, NSColor.labelColor);
    NSStackView *bar = Stack(NSUserInterfaceLayoutOrientationHorizontal, 8,
        codes ? @[title, Spacer(), self.reportButton, self.scan] : @[title, Spacer(), self.live]);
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
    FullWidth(blower, self.demoBlower);
    self.blowerHint = Note(@"");
    FullWidth(blower, self.blowerHint);

    NSStackView *cards = Stack(NSUserInterfaceLayoutOrientationVertical, 12, @[]);
    FullWidth(cards, Card(lamp));
    FullWidth(cards, Card(blower));
    return AtTop(cards);
}

- (NSView *)tundraCustomize {
    if (!self.settingsEntries) {
        char *json = macstream_settings();
        NSData *data = [NSData dataWithBytes:json length:strlen(json)];
        free(json);
        self.settingsEntries = Items([NSJSONSerialization JSONObjectWithData:data options:0 error:NULL]);
        self.settingDrafts = [NSMutableDictionary new];
    }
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
    [inspector addArrangedSubview:self.settingReference];
    FullWidth(inspector, self.settingTitle);
    FullWidth(inspector, self.settingDescription);
    FullWidth(inspector, self.settingCurrent);
    FullWidth(inspector, self.settingChoicesText);
    [inspector addArrangedSubview:self.settingChoice];
    FullWidth(inspector, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        self.settingRead, Spacer(), self.settingApply
    ]));
    FullWidth(inspector, self.settingHint);

    NSStackView *list = Stack(NSUserInterfaceLayoutOrientationVertical, 5, @[
        Label(@"Vehicle options", 15, NSFontWeightSemibold, NSColor.labelColor)
    ]);
    NSMutableArray<NSButton *> *buttons = [NSMutableArray arrayWithCapacity:self.settingsEntries.count];
    for (NSDictionary *entry in self.settingsEntries) {
        NSButton *option = [NSButton buttonWithTitle:String(entry[@"title"]) target:self action:@selector(selectCustomizeSetting:)];
        option.buttonType = NSButtonTypeToggle;
        option.alternateTitle = option.title;
        option.alignment = NSTextAlignmentLeft;
        option.tag = buttons.count;
        [buttons addObject:option];
        FullWidth(list, option);
    }
    self.settingButtons = buttons;
    self.selectedSettingRow = 0;
    self.settingButtons.firstObject.state = NSControlStateValueOn;
    self.settingButtons.firstObject.bezelColor = NSColor.controlAccentColor;
    CGFloat listWidth = 242;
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

- (void)selectCustomizeSetting:(NSButton *)sender {
    self.selectedSettingRow = sender.tag;
    for (NSButton *button in self.settingButtons) {
        button.state = (button == sender) ? NSControlStateValueOn : NSControlStateValueOff;
        button.bezelColor = (button == sender) ? NSColor.controlAccentColor : nil;
    }
    [self updateTundraSettings];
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
        self.settingHint.stringValue = did ? @"Read-only in this version."
            : @"Live read support is pending for this option.";
    }
}

- (NSView *)tundraEvidence {
    self.evidenceRead = [NSButton buttonWithTitle:@"Read Evidence" target:self action:@selector(readControlEvidence:)];
    self.evidenceCopy = [NSButton buttonWithTitle:@"Copy Evidence" target:self action:@selector(copyControlEvidence:)];
    self.evidenceSummary = Note(@"");
    self.evidenceRows = Stack(NSUserInterfaceLayoutOrientationVertical, 8, @[]);
    self.renderedEvidence = nil;
    NSStackView *panel = Stack(NSUserInterfaceLayoutOrientationVertical, 12, @[]);
    FullWidth(panel, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        Label(@"Main Body read checks", 16, NSFontWeightSemibold, NSColor.labelColor),
        Spacer(), self.evidenceCopy, self.evidenceRead
    ]));
    FullWidth(panel, self.evidenceSummary);
    FullWidth(panel, self.evidenceRows);
    return AtTop(Card(panel));
}

- (void)updateTundraEvidence:(BOOL)connected busy:(BOOL)busy {
    NSArray *evidence = Items(self.state[@"Evidence"]);
    self.evidenceRead.enabled = connected && !busy;
    self.evidenceRead.title = evidence.count ? @"Read Again" : @"Read Evidence";
    self.evidenceCopy.enabled = evidence.count > 0 && !busy;
    NSString *previous = String(self.state[@"EvidencePreviousTime"]);
    NSString *hint;
    if (busy) {
        hint = @"Waiting for Main Body replies…";
    } else if (previous.length) {
        NSInteger changes = [self.state[@"EvidenceChanges"] integerValue];
        hint = [NSString stringWithFormat:@"%ld %@ compared with %@.", (long)changes,
            changes == 1 ? @"difference" : @"differences", previous];
    } else if (evidence.count) {
        hint = @"Move one switch by hand, then read again to compare.";
    } else {
        hint = connected ? @"Ready to read with the truck awake." : @"Connect a WiCAN Pro v6 with the truck awake.";
    }
    if ([hint isEqualToString:self.evidenceHint] && [evidence isEqualToArray:self.renderedEvidence]) return;
    self.evidenceHint = hint;
    self.evidenceSummary.stringValue = hint;
    self.renderedEvidence = evidence;
    self.evidenceCopy.title = @"Copy Evidence";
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
    self.signalMapCopy = [NSButton buttonWithTitle:@"Copy" target:self action:@selector(copySignalMap:)];
    self.signalMapChangedOnly = [NSButton checkboxWithTitle:@"Changes only" target:self action:@selector(signalMapFilterChanged:)];
    self.signalMapSummary = Note(@"");
    self.signalMapScroll = [NSScrollView new];
    self.signalMapScroll.hasVerticalScroller = YES;
    self.signalMapScroll.drawsBackground = NO;
    [self.signalMapScroll setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationVertical];
    self.renderedSignalMap = nil;
    self.signalMapHint = nil;
    NSStackView *body = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(body, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[
        Label(@"Main Body and engine records", 16, NSFontWeightSemibold, NSColor.labelColor),
        Spacer(), self.signalMapChangedOnly, self.signalMapCopy, self.signalMapRead
    ]));
    FullWidth(body, self.signalMapSummary);
    FullWidth(body, self.signalMapScroll);
    NSView *view = [NSView new];
    Fill(view, body, 0, 0);
    return view;
}

- (void)updateTundraSignalMap:(BOOL)available busy:(BOOL)busy {
    NSArray *rows = Items(self.state[@"SignalMap"]);
    BOOL changedOnly = self.signalMapChangedOnly.state == NSControlStateValueOn;
    self.signalMapRead.enabled = available && !busy;
    self.signalMapRead.title = rows.count ? @"Read Again" : @"Read All";
    self.signalMapCopy.enabled = rows.count > 0 && !busy;
    NSString *previous = String(self.state[@"SignalMapPreviousTime"]);
    NSString *hint;
    if (busy) {
        hint = @"Reading Main Body and engine records. A full pass takes about 30 seconds.";
    } else if (previous.length) {
        NSInteger changes = [self.state[@"SignalMapChanges"] integerValue];
        hint = [NSString stringWithFormat:@"%ld %@ compared with %@.", (long)changes,
            changes == 1 ? @"difference" : @"differences", previous];
    } else if (rows.count) {
        hint = @"Change one thing on the truck, such as a door, window or light switch, then read again.";
    } else {
        hint = available ? @"Reads every Data List record that answered on this truck, with service 0x22 only."
            : @"Connect a WiCAN Pro v6 with the truck awake, or use Try Demo.";
    }
    NSString *key = [hint stringByAppendingString:changedOnly ? @"|changes" : @"|all"];
    if ([key isEqualToString:self.signalMapHint] && [rows isEqualToArray:self.renderedSignalMap]) return;
    self.signalMapHint = key;
    self.signalMapSummary.stringValue = hint;
    self.renderedSignalMap = rows;
    self.signalMapCopy.title = @"Copy";
    NSStackView *list = Stack(NSUserInterfaceLayoutOrientationVertical, 6, @[]);
    NSUInteger shown = 0;
    for (NSDictionary *row in rows) {
        NSString *change = String(row[@"Change"]), *status = String(row[@"Status"]);
        if (changedOnly && !change.length) continue;
        NSTextField *name = Label(String(row[@"Name"]), 13, NSFontWeightRegular, NSColor.labelColor);
        name.lineBreakMode = NSLineBreakByTruncatingTail;
        name.toolTip = name.stringValue;
        [name setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
        NSView *value = Chip(status);
        if ([status isEqualToString:@"READ OK"]) {
            NSTextField *bytes = Label(String(row[@"Detail"]), 12, NSFontWeightRegular, NSColor.labelColor);
            bytes.font = [NSFont monospacedSystemFontOfSize:12 weight:NSFontWeightRegular];
            value = bytes;
        }
        NSStackView *item = Stack(NSUserInterfaceLayoutOrientationVertical, 2, @[]);
        FullWidth(item, Stack(NSUserInterfaceLayoutOrientationHorizontal, 8, @[name, Spacer(), value]));
        if (change.length) {
            NSTextField *note = Note(change);
            note.textColor = NSColor.systemOrangeColor;
            FullWidth(item, note);
        }
        FullWidth(list, item);
        shown++;
    }
    if (!shown && rows.count) FullWidth(list, Card(Note(@"No changes in this read.")));
    [self.host layoutSubtreeIfNeeded];
    CGFloat width = self.signalMapScroll.contentSize.width;
    NSView *document = [[ScrollDocument alloc] initWithFrame:NSMakeRect(0, 0, width, 1)];
    document.autoresizingMask = NSViewWidthSizable;
    list.translatesAutoresizingMaskIntoConstraints = NO;
    [document addSubview:list];
    [NSLayoutConstraint activateConstraints:@[
        [list.topAnchor constraintEqualToAnchor:document.topAnchor],
        [list.leadingAnchor constraintEqualToAnchor:document.leadingAnchor],
        [list.trailingAnchor constraintEqualToAnchor:document.trailingAnchor]
    ]];
    self.signalMapScroll.documentView = document;
    [document layoutSubtreeIfNeeded];
    [document setFrameSize:NSMakeSize(width, ceil(NSHeight(list.frame)))];
}

- (NSView *)tundraCatalog {
    if (!self.catalogEntries) {
        char *json = macstream_catalog();
        NSData *data = [NSData dataWithBytes:json length:strlen(json)];
        free(json);
        self.catalogEntries = Items([NSJSONSerialization JSONObjectWithData:data options:0 error:NULL]);
    }
    self.catalogSearch = [NSSearchField new];
    self.catalogSearch.placeholderString = @"Search systems, operations or IDs";
    self.catalogSearch.accessibilityLabel = @"Search diagnostic catalog";
    self.catalogSearch.delegate = self;
    self.catalogCount = Label(@"", 12, NSFontWeightMedium, NSColor.secondaryLabelColor);
    self.catalogScroll = [NSScrollView new];
    self.catalogScroll.hasVerticalScroller = YES;
    self.catalogScroll.drawsBackground = NO;
    [self.catalogScroll setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationVertical];
    NSStackView *body = Stack(NSUserInterfaceLayoutOrientationVertical, 10, @[]);
    FullWidth(body, Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[self.catalogSearch, self.catalogCount]));
    FullWidth(body, self.catalogScroll);
    NSView *view = [NSView new];
    Fill(view, body, 0, 0);
    return view;
}

- (void)filterTundraCatalog {
    NSStackView *rows = Stack(NSUserInterfaceLayoutOrientationVertical, 5, @[]);
    NSArray<NSString *> *priorities = @[@"USB baseline", @"Validate first", @"Comfort and diagnostics", @"Further investigation"];
    NSString *query = [self.catalogSearch.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    NSInteger lastPriority = -1;
    NSUInteger count = 0;
    for (NSDictionary *entry in self.catalogEntries) {
        NSString *title = String(entry[@"title"]), *system = String(entry[@"system"]), *kind = String(entry[@"kind"]);
        NSString *identifier = String(entry[@"id"]), *status = String(entry[@"status"]);
        NSString *detail = [NSString stringWithFormat:@"%@  ·  %@  ·  %@", system, kind, identifier];
        NSString *search = [NSString stringWithFormat:@"%@ %@ %@", title, detail, status];
        if (query.length && ![search localizedCaseInsensitiveContainsString:query]) continue;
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
        FullWidth(rows, Card(Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[labels, Spacer(), Chip(status)])));
        count++;
    }
    if (!count) FullWidth(rows, Card(Note(@"No matches. Try a system name, operation, or ID.")));
    self.catalogCount.stringValue = [NSString stringWithFormat:@"%lu of %lu", (unsigned long)count, (unsigned long)self.catalogEntries.count];
    [self.host layoutSubtreeIfNeeded];
    CGFloat width = self.catalogScroll.contentSize.width;
    NSView *document = [[ScrollDocument alloc] initWithFrame:NSMakeRect(0, 0, width, 1)];
    document.autoresizingMask = NSViewWidthSizable;
    rows.translatesAutoresizingMaskIntoConstraints = NO;
    [document addSubview:rows];
    [NSLayoutConstraint activateConstraints:@[
        [rows.topAnchor constraintEqualToAnchor:document.topAnchor],
        [rows.leadingAnchor constraintEqualToAnchor:document.leadingAnchor],
        [rows.trailingAnchor constraintEqualToAnchor:document.trailingAnchor]
    ]];
    self.catalogScroll.documentView = document;
    [document layoutSubtreeIfNeeded];
    [document setFrameSize:NSMakeSize(width, ceil(NSHeight(rows.frame)))];
}

- (void)controlTextDidChange:(NSNotification *)notification {
    if (notification.object == self.catalogSearch) [self filterTundraCatalog];
}

- (void)tundraSectionChanged:(id)sender {
    NSInteger selection = self.tundraTabs.selectedSegment;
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
    NSTextField *title = Label(@"2023 Toyota Tundra", 24, NSFontWeightSemibold, NSColor.labelColor);
    self.tundraSession = Label(@"", 12, NSFontWeightMedium, NSColor.secondaryLabelColor);
    self.tundraTabs = [NSSegmentedControl segmentedControlWithLabels:@[@"Data List", @"Active Tests", @"Customize", @"Catalog", @"ECU Evidence", @"Signal Map"]
        trackingMode:NSSegmentSwitchTrackingSelectOne target:self action:@selector(tundraSectionChanged:)];
    self.tundraTabs.selectedSegment = 0;
    NSView *content = [NSView new];
    self.tundraSections = @[[self tundraDataList], [self tundraActiveTests], [self tundraCustomize], [self tundraCatalog], [self tundraEvidence], [self tundraSignalMap]];
    for (NSView *section in self.tundraSections) Fill(content, section, 0, 0);
    NSStackView *workspace = Stack(NSUserInterfaceLayoutOrientationVertical, 12, @[]);
    FullWidth(workspace, Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[title, Spacer(), self.tundraSession]));
    [workspace addArrangedSubview:self.tundraTabs];
    FullWidth(workspace, content);
    self.page = [NSView new];
    Fill(self.page, workspace, 0, 0);
    Fill(self.host, self.page, 0, 0);
    [self tundraSectionChanged:nil];
}

- (void)updateTundraPage {
    BOOL connected = [self.state[@"Connected"] boolValue] && [self.state[@"WiCAN"] boolValue];
    BOOL demo = [self.state[@"Connected"] boolValue] && [self.state[@"Demo"] boolValue];
    BOOL busy = [self.state[@"Busy"] boolValue];
    [self updateTundraEvidence:connected busy:busy];
    [self updateTundraSignalMap:connected || demo busy:busy];
    [self updateTundraSettings];
    self.tundraSession.stringValue = demo ? @"SIMULATED VEHICLE" : connected ? @"WiCAN" : @"OFFLINE";
    self.bodyRead.enabled = self.openingsRead.enabled = connected && !busy;
    self.demoLampTest.enabled = self.demoBlower.enabled = demo && !busy;
    BOOL running = [self.state[@"DemoLampRunning"] boolValue];
    self.demoLampTest.title = running ? @"Stop Lamp Test" : @"Run Lamp Test";
    NSString *test = String(self.state[@"ActiveTestResult"]);
    NSString *testState = test.length && demo ? test : @"NOT RUN";
    ShowChip(self.lampState, testState);
    self.demoLampResult.stringValue = !demo ? @"Use Try Demo. Live control needs vehicle validation."
        : running ? @"Simulated lamp on. Returns to normal after three seconds."
        : test.length ? @"Simulated lamp returned to normal control." : @"Runs for three seconds. You can stop it early.";
    NSInteger level = [self.state[@"DemoBlowerLevel"] integerValue];
    if (self.demoBlower.doubleValue != level) self.demoBlower.integerValue = level;
    self.blowerLevel.stringValue = demo ? [NSString stringWithFormat:@"%ld / 31", (long)level] : @"— / 31";
    self.blowerHint.stringValue = demo ? @"Moves the simulated blower through 32 discrete levels."
        : @"Techstream range 0–31. Try Demo to adjust the simulated blower.";
    NSString *hint = busy ? @"Waiting for diagnostics…" : connected ? @"Ready to read."
        : demo ? @"Opening probes need a WiCAN session." : @"Connect a WiCAN Pro v6.";
    NSArray *body = Items(self.state[@"Body"]), *openings = Items(self.state[@"Openings"]);
    BOOL hintChanged = ![hint isEqualToString:self.snapshotHint];
    if (hintChanged || ![body isEqualToArray:self.renderedBody]) {
        ReplaceBodyRows(self.bodySnapshot, body, hint);
        ShowChip(self.bodyStatus, ReadStatus(body));
    }
    if (hintChanged || ![openings isEqualToArray:self.renderedOpenings]) {
        ReplaceBodyRows(self.openingsSnapshot, openings, hint);
        ShowChip(self.openingsStatus, ReadStatus(openings));
    }
    self.snapshotHint = hint;
    self.renderedBody = body;
    self.renderedOpenings = openings;
}

- (void)render {
    NSInteger tab = self.tabs.selectedSegment;
    BOOL connected = [self.state[@"Connected"] boolValue], busy = [self.state[@"Busy"] boolValue];
    NSString *status = String(self.state[@"Status"]);
    if ([self.state[@"Demo"] boolValue]) {
        if (connected) status = @"Demo session";
        else if (Items(self.state[@"Modules"]).count) status = @"Disconnected · Demo results";
    }
    self.status.stringValue = status;
    self.status.textColor = connected ? NSColor.systemGreenColor : NSColor.secondaryLabelColor;
    self.demoButton.title = connected ? @"Disconnect" : @"Try Demo";
    self.demoButton.enabled = !busy;
    [self updateOverview];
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
        } else {
            [self buildDataPage:tab == 1];
        }
    }
    if (tab == 0) return;
    if (tab == 3) {
        [self updateTundraPage];
        return;
    }
    if (!self.scroll.documentView || tab == 1) [self renderRows:tab == 1];
    else [self updateSignals];
}

- (void)renderRows:(BOOL)codes {
    NSRect oldBounds = self.scroll.contentView.bounds;
    self.reportButton.title = @"Copy Report";
    self.rows = Stack(NSUserInterfaceLayoutOrientationVertical, 9, @[]);
    if (codes) [self insertModules];
    else [self insertSignals];
    [self.host layoutSubtreeIfNeeded];
    CGFloat width = self.scroll.contentSize.width;
    NSView *document = [[ScrollDocument alloc] initWithFrame:NSMakeRect(0, 0, width, 1)];
    document.autoresizingMask = NSViewWidthSizable;
    self.rows.translatesAutoresizingMaskIntoConstraints = NO;
    [document addSubview:self.rows];
    [NSLayoutConstraint activateConstraints:@[
        [self.rows.topAnchor constraintEqualToAnchor:document.topAnchor],
        [self.rows.leadingAnchor constraintEqualToAnchor:document.leadingAnchor],
        [self.rows.trailingAnchor constraintEqualToAnchor:document.trailingAnchor],
    ]];
    self.scroll.documentView = document;
    [document layoutSubtreeIfNeeded];
    [document setFrameSize:NSMakeSize(width, ceil(NSHeight(self.rows.frame)))];
    NSRect bounded = [self.scroll.contentView constrainBoundsRect:oldBounds];
    [self.scroll.contentView scrollToPoint:bounded.origin];
    [self.scroll reflectScrolledClipView:self.scroll.contentView];
}

- (void)insertModules {
    NSArray *modules = Items(self.state[@"Modules"]);
    BOOL busy = [self.state[@"Busy"] boolValue];
    BOOL connected = [self.state[@"Connected"] boolValue];
    self.scan.enabled = connected && !busy;
    self.scan.title = busy ? @"Working…" : @"Scan Modules";
    self.reportButton.enabled = modules.count > 0 && !busy;
    if (modules.count == 0) {
        NSString *hint = @"Connect an adapter or start a demo, then scan for trouble codes.";
        if (busy) hint = @"Waiting for diagnostic responses…";
        else if (connected) hint = @"Select Scan Modules to read trouble codes.";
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
            FullWidth(content, Stack(NSUserInterfaceLayoutOrientationHorizontal, 10, @[
                Label(String(code[@"Code"]), 14, NSFontWeightBold, NSColor.labelColor), Note(String(code[@"Status"]))
            ]));
        }
        FullWidth(self.rows, Card(content));
    }
}

- (void)insertSignals {
    NSArray *signals = Items(self.state[@"Signals"]);
    if (signals.count == 0) {
        FullWidth(self.rows, Card(Note(@"Waiting for an ECU that advertises supported live data.")));
    }
    for (NSDictionary *signal in signals) {
        NSTextField *value = Label(@"—", 20, NSFontWeightMedium, NSColor.labelColor);
        value.font = [NSFont monospacedDigitSystemFontOfSize:20 weight:NSFontWeightMedium];
        Plot *plot = [Plot new];
        [plot.heightAnchor constraintEqualToConstant:30].active = YES;
        NSStackView *line = Stack(NSUserInterfaceLayoutOrientationHorizontal, 12, @[
            Label(String(signal[@"Name"]), 14, NSFontWeightSemibold, NSColor.labelColor), Spacer(), value,
        ]);
        NSStackView *content = Stack(NSUserInterfaceLayoutOrientationVertical, 3, @[]);
        FullWidth(content, line);
        FullWidth(content, plot);
        FullWidth(self.rows, Card(content));
    }
    [self updateSignals];
}

- (void)updateSignals {
    NSArray *signals = Items(self.state[@"Signals"]);
    self.live.title = [self.state[@"Live"] boolValue] ? @"Pause Live Data" : @"Start Live Data";
    self.live.enabled = [self.state[@"Connected"] boolValue] && ![self.state[@"Busy"] boolValue] &&
        (signals.count > 0 || [self.state[@"WiCAN"] boolValue]);
    NSString *error = String(self.state[@"LiveError"]);
    self.liveHint.stringValue = error.length ? error : @"Live readings use the PIDs advertised by the connected powertrain ECU.";
    // An empty or newly connected session replaces the previous set of charts.
    NSUInteger expected = MAX(signals.count, 1);
    if (self.scroll.documentView && self.rows.arrangedSubviews.count != expected) {
        self.scroll.documentView = nil;
        [self renderRows:NO];
        return;
    }
    for (NSUInteger i = 0; i < signals.count; i++) {
        NSDictionary *signal = signals[i];
        NSBox *card = (NSBox *)self.rows.arrangedSubviews[i];
        NSStackView *content = (NSStackView *)[card.contentView subviews].firstObject;
        NSStackView *line = (NSStackView *)content.arrangedSubviews[0];
        NSTextField *value = (NSTextField *)line.arrangedSubviews[2];
        Plot *plot = (Plot *)content.arrangedSubviews[1];
        NSString *reading = String(signal[@"Reading"]);
        NSArray *history = Items(signal[@"History"]);
        value.stringValue = history.count ? [NSString stringWithFormat:@"%@ %@", reading, signal[@"Unit"]] : reading;
        plot.values = history;
        plot.needsDisplay = YES;
    }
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
