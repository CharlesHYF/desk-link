/**
 * 压测本机 Sunshine 权限查询与短时检查请求的鉴权和响应
 * 创建日期：2026-12-09
 * 修改日期：2026-12-09
 */
import http from "k6/http";
import { check, sleep } from "k6";

const discovery = JSON.parse(open(__ENV.DESKLINK_PERMISSION_STRESS_FILE));
const baseURL = `http://${discovery.address}/desklink.v1.LocalService/`;
const headers = {
	"Content-Type": "application/json",
	"Connect-Protocol-Version": "1",
	Authorization: `Bearer ${discovery.token}`,
};

export const options = {
	scenarios: {
		read: {
			executor: "constant-arrival-rate",
			exec: "queryPermissions",
			rate: 20,
			timeUnit: "1s",
			duration: "12s",
			preAllocatedVUs: 5,
		},
		write: {
			executor: "constant-arrival-rate",
			exec: "updatePermissions",
			rate: 5,
			timeUnit: "1s",
			duration: "12s",
			preAllocatedVUs: 3,
		},
		rejected: {
			executor: "constant-arrival-rate",
			exec: "rejectUnauthenticated",
			rate: 5,
			timeUnit: "1s",
			duration: "12s",
			preAllocatedVUs: 3,
		},
	},
	thresholds: {
		checks: ["rate>0.99"],
		"http_req_duration{scenario:read}": ["p(95)<100"],
		"http_req_duration{scenario:write}": ["p(95)<250"],
		"http_req_duration{scenario:rejected}": ["p(95)<100"],
		"http_req_failed{scenario:read}": ["rate<0.01"],
		"http_req_failed{scenario:write}": ["rate<0.01"],
		dropped_iterations: ["count==0"],
	},
};

export function queryPermissions() {
	const response = http.post(`${baseURL}GetSunshinePermissionStatus`, "{}", {
		headers,
	});

	check(response, {
		"读取独立键鼠状态": (reply) => reply.status === 200 && reply.json("input.status") === "denied",
	});
}

export function updatePermissions() {
	const start = http.post(`${baseURL}UpdateSunshinePermissionCheck`, JSON.stringify({
		action: "SUNSHINE_PERMISSION_CHECK_ACTION_START",
	}), {
		headers,
	});
	const request = http.post(`${baseURL}RequestSunshinePermission`, JSON.stringify({
		kind: "SUNSHINE_PERMISSION_KIND_INPUT",
	}), {
		headers,
	});
	const cancel = http.post(`${baseURL}UpdateSunshinePermissionCheck`, JSON.stringify({
		action: "SUNSHINE_PERMISSION_CHECK_ACTION_CANCEL",
	}), {
		headers,
	});

	check(start, {
		"开始短时检查": (reply) => reply.status === 200 && reply.json("status.input.status") === "denied",
	});
	check(request, {
		"申请响应只确认已发起": (reply) => reply.status === 200 && reply.json("isRequested") === true,
	});
	check(cancel, {
		"结束短时检查": (reply) => reply.status === 200,
	});
}

export function rejectUnauthenticated() {
	const response = http.post(`${baseURL}RequestSunshinePermission`, JSON.stringify({
		kind: "SUNSHINE_PERMISSION_KIND_INPUT",
	}), {
		headers: {
			"Content-Type": "application/json",
			"Connect-Protocol-Version": "1",
		},
		responseCallback: http.expectedStatuses(401),
	});

	check(response, {
		"无权限令牌拒绝申请": (reply) => reply.status === 401,
	});

	sleep(0.01);
}
