/**
 * 压测本机确认请求核验接口及其响应结果
 * 创建日期：2026-12-09
 * 修改日期：2026-12-09
 */
import { check } from 'k6';
import http from 'k6/http';

const DISCOVERY = JSON.parse(open(`${__ENV.DESKLINK_CONFIRM_VERIFY_STRESS_DIR}/local-api.json`));
const REQUEST_ID = open(`${__ENV.DESKLINK_CONFIRM_VERIFY_STRESS_DIR}/request-id`).trim();
const VERIFY_URL = `http://${DISCOVERY.address}/desklink.v1.LocalService/VerifyConnectRequest`;
const REQUEST_OPTIONS = {
	headers: {
		'Content-Type': 'application/json',
		'Connect-Protocol-Version': '1',
		Authorization: `Bearer ${DISCOVERY.token}`,
	},
};

export const options = {
	scenarios: {
		verify_connect_request: {
			executor: 'constant-arrival-rate',
			rate: 100,
			timeUnit: '1s',
			duration: '15s',
			preAllocatedVUs: 10,
			maxVUs: 50,
		},
	},
	thresholds: {
		checks: ['rate>0.99'],
		dropped_iterations: ['count==0'],
		http_req_duration: ['p(95)<50'],
		http_req_failed: ['rate<0.01'],
	},
};

export default function verifyConnectRequest() {
	const pending = http.post(VERIFY_URL, JSON.stringify({ requestId: REQUEST_ID }), REQUEST_OPTIONS);
	const unknown = http.post(VERIFY_URL, JSON.stringify({ requestId: 'unknown-request' }), REQUEST_OPTIONS);

	check(pending, {
		'当前请求仍待处理': (response) => response.status === 200 && response.json('isPending') === true,
	});
	check(unknown, {
		'未知请求不可答复': (response) => response.status === 200 && response.json('isPending') !== true,
	});
}
