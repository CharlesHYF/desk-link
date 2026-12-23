/**
 * 核验已认证的旧会话停止重传不会结束替代会话
 * 创建日期：2026-12-09
 * 修改日期：2026-12-09
 */
import { check } from "k6";
import http from "k6/http";

const discovery = JSON.parse(open(`${__ENV.DESKLINK_RUNTIME_STRESS_DIR}/local-api.json`));
const baseURL = `http://${discovery.address}`;
const sessionStatus = `${baseURL}/stress/connection`;
const endConnection = `${baseURL}/desklink.v1.ConnectionService/EndConnection`;
const headers = {
	"Content-Type": "application/json",
	"Connect-Protocol-Version": "1",
	Authorization: `Bearer ${discovery.token}`,
};

export const options = {
	scenarios: {
		retryOldSession: {
			executor: "constant-arrival-rate",
			rate: 100,
			timeUnit: "1s",
			duration: "12s",
			preAllocatedVUs: 40,
			maxVUs: 40,
		},
	},
	thresholds: {
		checks: ["rate>0.99"],
		dropped_iterations: ["count==0"],
		http_req_duration: ["p(95)<50"],
		http_req_failed: ["rate<0.01"],
	},
};

export function setup() {
	const response = http.get(sessionStatus, { headers });
	const status = response.json();
	if (response.status !== 200 || status.previousSession === status.expectedSession ||
		status.expectedSession !== status.currentSession) {
		throw new Error("无法核验替代会话已建立");
	}

	return status;
}

export default function retryOldSession(configuration) {
	const payload = JSON.stringify({
		deviceId: configuration.deviceId,
		sessionId: configuration.previousSession,
	});
	const response = http.post(endConnection, payload, { headers });
	const state = http.get(sessionStatus, { headers });

	check(response, {
		"原会话已结束时重传成功": (current) => current.status === 200,
	});
	check(state, {
		"替代会话保持有效": (current) => current.status === 200 && current.json("currentSession") === configuration.expectedSession,
	});
}

export function teardown(configuration) {
	const payload = JSON.stringify({
		deviceId: configuration.deviceId,
		sessionId: configuration.expectedSession,
	});
	const response = http.post(endConnection, payload, { headers });
	const state = http.get(sessionStatus, { headers });

	check(response, {
		"当前会话可以按编号结束": (current) => current.status === 200,
	});
	check(state, {
		"当前会话已经结束": (current) => current.status === 200 && current.json("currentSession") === "",
	});
}
