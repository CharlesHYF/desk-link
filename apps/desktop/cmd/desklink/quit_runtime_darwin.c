// 包装 AppKit 退出处理器并核验系统发送方
// 创建日期：2026-12-09
// 修改日期：2026-12-09

#include "quit_runtime_darwin.h"
#include <Security/Security.h>

static _Thread_local desklinkQuitSource currentQuitSource;
static AEEventHandlerUPP originalQuitHandler = NULL;
static SRefCon originalQuitRefcon = NULL;

desklinkQuitSource getQuitSource(void) {
	return currentQuitSource;
}

static OSErr observeQuit(const AppleEvent *event, AppleEvent *reply, SRefCon context) {
	desklinkQuitSource previous = currentQuitSource;
	currentQuitSource = (desklinkQuitSource){0};

	DescType descriptorType = typeNull;
	Size actualSize = 0;
	OSType reason = 0;
	OSErr status = AEGetParamPtr(event, kAEQuitReason, typeWildCard, &descriptorType, &reason, sizeof(reason), &actualSize);

	if (status == errAEDescNotFound) {
		status = AEGetAttributePtr(event, keyActualSenderAuditToken, typeAuditToken, &descriptorType,
			&currentQuitSource.sender, sizeof(currentQuitSource.sender), &actualSize);
		currentQuitSource.isCandidate = status == noErr && actualSize == sizeof(currentQuitSource.sender);
	}

	OSErr result = originalQuitHandler(event, reply, originalQuitRefcon);
	currentQuitSource = previous;
	return result;
}

OSErr installQuitObserver(void) {
	if (originalQuitHandler != NULL) {
		return noErr;
	}

	OSErr status = AEGetEventHandler(kCoreEventClass, kAEQuitApplication, &originalQuitHandler, &originalQuitRefcon, false);
	if (status != noErr || originalQuitHandler == NULL) {
		originalQuitHandler = NULL;
		return status == noErr ? errAEHandlerNotFound : status;
	}

	status = AEInstallEventHandler(kCoreEventClass, kAEQuitApplication, observeQuit, NULL, false);
	if (status != noErr) {
		originalQuitHandler = NULL;
	}

	return status;
}

bool verifyDockQuit(desklinkQuitSource source) {
	const void *keys[] = {kSecGuestAttributeAudit};
	CFDataRef token = CFDataCreate(kCFAllocatorDefault, (const UInt8 *)&source.sender, sizeof(source.sender));
	if (token == NULL) {
		return false;
	}

	const void *values[] = {token};
	CFDictionaryRef attributes = CFDictionaryCreate(kCFAllocatorDefault, keys, values, 1,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFRelease(token);
	if (attributes == NULL) {
		return false;
	}

	SecCodeRef guest = NULL;
	OSStatus status = SecCodeCopyGuestWithAttributes(NULL, attributes, kSecCSDefaultFlags, &guest);
	CFRelease(attributes);
	if (status != errSecSuccess) {
		return false;
	}

	SecRequirementRef requirement = NULL;
	status = SecRequirementCreateWithString(CFSTR("anchor apple and identifier \"com.apple.dock\""), kSecCSDefaultFlags, &requirement);
	if (status == errSecSuccess) {
		status = SecCodeCheckValidity(guest, kSecCSDefaultFlags, requirement);
		CFRelease(requirement);
	}

	CFRelease(guest);
	return status == errSecSuccess;
}
