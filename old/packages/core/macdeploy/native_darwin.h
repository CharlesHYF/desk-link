// 声明 macOS 主控台与进程参数查询
// 创建日期：2026-12-09
// 修改日期：2026-12-09

#include <libproc.h>
#include <sys/proc.h>
#include <sys/types.h>

int desklink_get_console_user(uid_t *uid, gid_t *gid);
int desklink_get_process_arguments(int pid, char *buffer, size_t *size);
int desklink_list_process_ids(uint32_t uid, void *buffer, int size);
