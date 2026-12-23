// 接收 launchd 交付的后台激活监听描述符
// 创建日期：2026-12-09
// 修改日期：2026-12-09

#include <launch.h>
#include <stdlib.h>
#include <unistd.h>

int desklink_activation_fd(int *primary) {
	int *descriptors = NULL;
	size_t count = 0;
	int result = launch_activate_socket("Activation", &descriptors, &count);

	if (result != 0) {
		return result;
	}

	if (count != 1) {
		for (size_t index = 0; index < count; index++) {
			close(descriptors[index]);
		}

		free(descriptors);
		return -1;
	}

	*primary = descriptors[0];
	free(descriptors);
	return 0;
}
