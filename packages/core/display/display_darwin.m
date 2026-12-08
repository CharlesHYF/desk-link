/**
 * 通过 CoreGraphics 与 AppKit 查询活动显示器、显示模式与 HDR 状态
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */

#import <AppKit/AppKit.h>
#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

#define MAX_DISPLAY_COUNT 32

/**
 * 去掉名称里的制表符与换行，避免破坏按行解析的文本。
 */
static NSString *sanitizeName(NSString *name) {
	NSString *cleaned = [name stringByReplacingOccurrencesOfString:@"\t" withString:@" "];
	cleaned = [cleaned stringByReplacingOccurrencesOfString:@"\n" withString:@" "];
	cleaned = [cleaned stringByReplacingOccurrencesOfString:@"\r" withString:@" "];
	return cleaned;
}

/**
 * 按显示器 ID 查找对应的 NSScreen，找不到返回 nil。
 */
static NSScreen *findScreen(CGDirectDisplayID displayID) {
	for (NSScreen *screen in [NSScreen screens]) {
		NSNumber *screenNumber = screen.deviceDescription[@"NSScreenNumber"];
		if (screenNumber != nil && [screenNumber unsignedIntValue] == displayID) {
			return screen;
		}
	}
	return nil;
}

/**
 * 追加一块显示器的模式行，每行格式为 M、宽、高、刷新率、是否原生。
 */
static void appendModeLines(NSMutableString *output, CGDirectDisplayID displayID) {
	NSDictionary *options = @{(NSString *)kCGDisplayShowDuplicateLowResolutionModes: @YES};
	CFArrayRef modes = CGDisplayCopyAllDisplayModes(displayID, (__bridge CFDictionaryRef)options);
	if (modes == NULL) {
		return;
	}

	for (CFIndex index = 0; index < CFArrayGetCount(modes); index++) {
		CGDisplayModeRef mode = (CGDisplayModeRef)CFArrayGetValueAtIndex(modes, index);
		uint32_t flags = CGDisplayModeGetIOFlags(mode);
		int isNative = (flags & kDisplayModeNativeFlag) != 0;
		[output appendFormat:@"M\t%zu\t%zu\t%.3f\t%d\n",
			CGDisplayModeGetPixelWidth(mode),
			CGDisplayModeGetPixelHeight(mode),
			CGDisplayModeGetRefreshRate(mode),
			isNative];
	}

	CFRelease(modes);
}

/**
 * 查询全部活动显示器，返回需由调用方 free 的 UTF-8 文本。
 * 显示器行格式为 D、ID、是否主屏、HDR 是否开启、HDR 是否支持、名称；失败时返回 NULL 并写入 errorCode。
 */
char *DeskLinkQueryDisplays(int *errorCode) {
	@autoreleasepool {
		CGDirectDisplayID displayIDs[MAX_DISPLAY_COUNT];
		uint32_t displayCount = 0;
		CGError result = CGGetActiveDisplayList(MAX_DISPLAY_COUNT, displayIDs, &displayCount);
		if (result != kCGErrorSuccess) {
			*errorCode = (int)result;
			return NULL;
		}

		NSMutableString *output = [NSMutableString string];
		for (uint32_t index = 0; index < displayCount; index++) {
			CGDirectDisplayID displayID = displayIDs[index];
			if (CGDisplayMirrorsDisplay(displayID) != kCGNullDirectDisplay) {
				continue;
			}

			NSScreen *screen = findScreen(displayID);
			NSString *name = [NSString stringWithFormat:@"显示器 %u", index + 1];
			int isHDR = 0;
			if (screen != nil) {
				name = screen.localizedName;
				isHDR = screen.maximumPotentialExtendedDynamicRangeColorComponentValue > 1.0;
			}

			[output appendFormat:@"D\t%u\t%d\t%d\t%d\t%@\n",
				displayID,
				CGDisplayIsMain(displayID) ? 1 : 0,
				isHDR,
				isHDR,
				sanitizeName(name)];
			appendModeLines(output, displayID);
		}

		*errorCode = 0;
		return strdup([output UTF8String]);
	}
}
