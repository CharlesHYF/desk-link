// 包装 AppKit 退出处理器并核验系统发送方
// 创建日期：2026-12-09
// 修改日期：2026-12-09

#pragma once
#include <CoreServices/CoreServices.h>

typedef struct {
	bool isCandidate;
	audit_token_t sender;
} desklinkQuitSource;
desklinkQuitSource getQuitSource(void);
OSErr installQuitObserver(void);
bool verifyDockQuit(desklinkQuitSource source);
