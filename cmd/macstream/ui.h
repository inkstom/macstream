#pragma once

void app_run(void);
void app_update(const char *state);
void app_finish(void);

#ifdef __OBJC__
@class NSWindow, NSButton;
void OpenRecording(NSWindow *parent, NSButton *button);
#endif
