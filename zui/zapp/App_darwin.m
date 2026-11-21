// This file sets up a few minimum functions to run an app nativly on macs.

// +build !js,zui

#include <Cocoa/Cocoa.h>

void *SharedApplication(void) {
	return [NSApplication sharedApplication];
}

/*
// Run starts the app in the background, but on main thread
void Run() {
    static bool running = false;
    if (running) {
       return;
    }
    running = true;
    @autoreleasepool {
        NSApplication* a = (NSApplication*)SharedApplication();
        [a setActivationPolicy:NSApplicationActivationPolicyRegular];
        [a activateIgnoringOtherApps : YES];
        dispatch_async(dispatch_get_main_queue(), ^{
            NSLog(@"Dispatch Run1\n");
            [a run];
            NSLog(@"Dispatch run() done\n");
       });
       NSLog(@"Dispatch Run exited\n");
	}
}
*/

void RunLoopRun() {
    CFRunLoopRun();
}

