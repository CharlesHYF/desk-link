// 读取 macOS 主控台用户与固定进程的启动参数
// 创建日期：2026-12-09
// 修改日期：2026-12-09

#include "native_darwin.h"

#include <SystemConfiguration/SystemConfiguration.h>
#include <errno.h>
#include <sys/sysctl.h>

int desklink_get_console_user(uid_t *uid, gid_t *gid) {
	CFStringRef name = SCDynamicStoreCopyConsoleUser(NULL, uid, gid);
	if (name == NULL) {
		return 0;
	}

	const int is_valid = CFStringCompare(name, CFSTR("loginwindow"), 0) != kCFCompareEqualTo &&
		CFStringCompare(name, CFSTR("_mbsetupuser"), 0) != kCFCompareEqualTo;
	CFRelease(name);
	return is_valid;
}

int desklink_get_process_arguments(int pid, char *buffer, size_t *size) {
	int name[] = {CTL_KERN, KERN_PROCARGS2, pid};
	return sysctl(name, sizeof(name) / sizeof(name[0]), buffer, size, NULL, 0);
}

int desklink_list_process_ids(uint32_t uid, void *buffer, int size) {
	errno = 0;
	return proc_listpids(PROC_UID_ONLY, uid, buffer, size);
}
