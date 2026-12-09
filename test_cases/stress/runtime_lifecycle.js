/**
 * 压测本机认证控制接口的读状态与并发停止受理
 * 创建日期：2026-12-09
 * 修改日期：2026-12-09
 */
import { check } from 'k6';
import http from 'k6/http';

const discovery = JSON.parse(open(`${__ENV.DESKLINK_RUNTIME_STRESS_DIR}/local-api.json`));
const root = `http://${discovery.address}/desklink.v1.RuntimeLifecycleService`;
const requestId = 'b'.repeat(64);
const headers = {
	'Content-Type': 'application/json',
	'Connect-Protocol-Version': '1',
	Authorization: `Bearer ${discovery.token}`,
};

export const options = {
	scenarios: {
		runtimeLifecycle: {
			executor: 'constant-arrival-rate',
			rate: 100,
			timeUnit: '1s',
			duration: '12s',
			preAllocatedVUs: 40,
			maxVUs: 40,
		},
	},
	thresholds: {
		checks: ['rate>0.99'],
		dropped_iterations: ['count==0'],
		http_req_duration: ['p(95)<50'],
		http_req_failed: ['rate<0.01'],
	},
};

export function setup() {
	const status = http.post(`${root}/GetRuntimeStatus`, '{}', { headers });
	const instanceId = status.json('instanceId');
	if (status.status !== 200 || typeof instanceId !== 'string') {
		throw new Error('无法读取测试后台实例');
	}

	const initial = http.post(`${root}/StopRuntime`, JSON.stringify({ instanceId, requestId }), { headers });
	const operationId = initial.json('operation.operationId');
	if (initial.status !== 200 || typeof operationId !== 'string') {
		throw new Error('无法取得测试停止编号');
	}

	return {
		instanceId,
		operationId,
	};
}

export default function verifyLifecycle(configuration) {
	const payload = JSON.stringify({ instanceId: configuration.instanceId, requestId });
	const status = http.post(`${root}/GetRuntimeStatus`, '{}', { headers });
	const repeated = http.post(`${root}/StopRuntime`, payload, { headers });
	const denied = http.post(`${root}/StopRuntime`, payload, {
		headers: {
			'Content-Type': 'application/json',
			'Connect-Protocol-Version': '1',
		},
		responseCallback: http.expectedStatuses(401),
	});

	check(status, {
		'状态绑定当前停止操作': (response) => response.status === 200 && response.json('stopOperation.operationId') === configuration.operationId,
	});
	check(repeated, {
		'重传只返回原操作': (response) => response.status === 200 && response.json('operation.operationId') === configuration.operationId,
	});
	check(denied, {
		'无令牌拒绝': (response) => response.status === 401,
	});
}
