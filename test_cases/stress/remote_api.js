/**
 * desk-link tailnet 接口与本地接口的 k6 压测脚本
 * 创建日期：2026-12-04
 * 修改日期：2026-12-08
 */

import http from 'k6/http';
import { check } from 'k6';

const DISCOVERY = JSON.parse(open(__ENV.DISCOVERY_FILE));
const REMOTE_URL = `http://${__ENV.REMOTE_ADDR}`;
const LOCAL_URL = `http://${DISCOVERY.address}`;
const DURATION = '20s';

const JSON_HEADERS = {
	'Content-Type': 'application/json',
	'Connect-Protocol-Version': '1',
};

export const options = {
	scenarios: {
		host_info: {
			executor: 'constant-arrival-rate',
			rate: 200,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 20,
			maxVUs: 100,
			exec: 'getHostInfo',
		},
		session_cycle: {
			executor: 'constant-vus',
			vus: 1,
			duration: DURATION,
			exec: 'sessionCycle',
		},
		local_status: {
			executor: 'constant-arrival-rate',
			rate: 50,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 5,
			maxVUs: 50,
			exec: 'getLocalStatus',
		},
		peer_host_info: {
			executor: 'constant-arrival-rate',
			rate: 50,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 5,
			maxVUs: 50,
			exec: 'getPeerHostInfo',
		},
		local_without_token: {
			executor: 'constant-arrival-rate',
			rate: 50,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 5,
			maxVUs: 50,
			exec: 'getLocalStatusWithoutToken',
		},
		connect_code_info: {
			executor: 'constant-arrival-rate',
			rate: 100,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 10,
			maxVUs: 50,
			exec: 'getConnectCodeInfo',
		},
		connect_code_refresh: {
			executor: 'constant-arrival-rate',
			rate: 50,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 5,
			maxVUs: 50,
			exec: 'refreshConnectCode',
		},
		fixed_password_cycle: {
			executor: 'constant-arrival-rate',
			rate: 2,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 2,
			maxVUs: 10,
			exec: 'setAndClearFixedPassword',
		},
		code_wrong_attempts: {
			executor: 'constant-arrival-rate',
			rate: 20,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 5,
			maxVUs: 50,
			exec: 'requestSessionWithWrongCode',
		},
	},
	thresholds: {
		'http_req_duration{scenario:host_info}': ['p(95)<50'],
		'http_req_failed{scenario:host_info}': ['rate<0.01'],
		'http_req_duration{scenario:session_cycle}': ['p(95)<50'],
		'http_req_failed{scenario:session_cycle}': ['rate<0.01'],
		'http_req_duration{scenario:local_status}': ['p(95)<50'],
		'http_req_failed{scenario:local_status}': ['rate<0.01'],
		'http_req_duration{scenario:peer_host_info}': ['p(95)<50'],
		'http_req_failed{scenario:peer_host_info}': ['rate<0.01'],
		'http_req_duration{scenario:local_without_token}': ['p(95)<50'],
		'http_req_duration{scenario:connect_code_info}': ['p(95)<50'],
		'http_req_failed{scenario:connect_code_info}': ['rate<0.01'],
		'http_req_duration{scenario:connect_code_refresh}': ['p(95)<50'],
		'http_req_failed{scenario:connect_code_refresh}': ['rate<0.01'],
		'http_req_duration{scenario:fixed_password_cycle}': ['p(95)<500'],
		'http_req_failed{scenario:fixed_password_cycle}': ['rate<0.01'],
		'http_req_duration{scenario:code_wrong_attempts}': ['p(95)<50'],
		checks: ['rate>0.99'],
	},
};

export function getHostInfo() {
	const response = http.post(`${REMOTE_URL}/desklink.v1.HostInfoService/GetHostInfo`, '{}', { headers: JSON_HEADERS });

	check(response, {
		'GetHostInfo 返回 200': (reply) => reply.status === 200,
		'GetHostInfo 含设备名': (reply) => reply.json('hostInfo.deviceName') === 'work-mac',
		'GetHostInfo 含编码器': (reply) => (reply.json('hostInfo.encoder.codecs') || []).length >= 1,
	});
}

export function sessionCycle() {
	const request = http.post(
		`${REMOTE_URL}/desklink.v1.SessionService/RequestSession`,
		JSON.stringify({ clientId: 'stress-client', clientName: 'stress', authMethod: 'AUTH_METHOD_SAME_ACCOUNT' }),
		{ headers: JSON_HEADERS },
	);

	const isRequested = check(request, {
		'RequestSession 返回 200': (reply) => reply.status === 200,
		'RequestSession 返回令牌': (reply) => (reply.json('sessionToken') || '').length === 64,
	});

	if (!isRequested) {
		return;
	}

	const heartbeat = http.post(
		`${REMOTE_URL}/desklink.v1.SessionService/Heartbeat`,
		JSON.stringify({ sessionId: request.json('sessionId') }),
		{ headers: Object.assign({ 'x-desklink-session-token': request.json('sessionToken') }, JSON_HEADERS) },
	);

	check(heartbeat, {
		'Heartbeat 返回 200': (reply) => reply.status === 200,
		'Heartbeat 返回租约秒数': (reply) => Number(reply.json('leaseSeconds')) > 0,
	});

	if (__ITER % 2 === 1) {
		const localEnd = http.post(`${LOCAL_URL}/desklink.v1.LocalService/EndActiveSession`, '{}', {
			headers: Object.assign({ Authorization: `Bearer ${DISCOVERY.token}` }, JSON_HEADERS),
		});

		check(localEnd, { 'EndActiveSession 返回 200': (reply) => reply.status === 200 });

		return;
	}

	const end = http.post(
		`${REMOTE_URL}/desklink.v1.SessionService/EndSession`,
		JSON.stringify({ sessionId: request.json('sessionId') }),
		{ headers: Object.assign({ 'x-desklink-session-token': request.json('sessionToken') }, JSON_HEADERS) },
	);

	check(end, { 'EndSession 返回 200': (reply) => reply.status === 200 });
}

export function getLocalStatus() {
	const response = http.post(`${LOCAL_URL}/desklink.v1.LocalService/GetLocalStatus`, '{}', {
		headers: Object.assign({ Authorization: `Bearer ${DISCOVERY.token}` }, JSON_HEADERS),
	});

	check(response, { 'GetLocalStatus 返回 200': (reply) => reply.status === 200 });
}

export function getLocalStatusWithoutToken() {
	const response = http.post(`${LOCAL_URL}/desklink.v1.LocalService/GetLocalStatus`, '{}', {
		headers: JSON_HEADERS,
		responseCallback: http.expectedStatuses(401),
	});

	check(response, { '无令牌被拒绝为 401': (reply) => reply.status === 401 });
}

const LOCAL_HEADERS = Object.assign({ Authorization: `Bearer ${DISCOVERY.token}` }, JSON_HEADERS);

export function getPeerHostInfo() {
	const offline = http.post(`${LOCAL_URL}/desklink.v1.ConnectionService/GetPeerHostInfo`, JSON.stringify({ deviceId: 'stress-peer' }), {
		headers: LOCAL_HEADERS,
		responseCallback: http.expectedStatuses(503),
	});

	check(offline, {
		'GetPeerHostInfo 对端离线返回 unavailable': (reply) => reply.status === 503 && reply.json('code') === 'unavailable',
	});

	const empty = http.post(`${LOCAL_URL}/desklink.v1.ConnectionService/GetPeerHostInfo`, '{}', {
		headers: LOCAL_HEADERS,
		responseCallback: http.expectedStatuses(400),
	});

	check(empty, {
		'GetPeerHostInfo 空 device_id 返回 invalid_argument': (reply) => reply.status === 400 && reply.json('code') === 'invalid_argument',
	});
}

export function getConnectCodeInfo() {
	const response = http.post(`${LOCAL_URL}/desklink.v1.LocalService/GetConnectCodeInfo`, '{}', { headers: LOCAL_HEADERS });

	check(response, {
		'GetConnectCodeInfo 返回 200': (reply) => reply.status === 200,
		'GetConnectCodeInfo 临时码为 6 位': (reply) => /^\d{6}$/.test(reply.json('temporaryCode')),
	});
}

export function refreshConnectCode() {
	const response = http.post(`${LOCAL_URL}/desklink.v1.LocalService/RefreshConnectCode`, '{}', { headers: LOCAL_HEADERS });

	check(response, {
		'RefreshConnectCode 返回 200': (reply) => reply.status === 200,
		'RefreshConnectCode 临时码为 6 位': (reply) => /^\d{6}$/.test(reply.json('temporaryCode')),
	});
}

export function setAndClearFixedPassword() {
	const setResponse = http.post(`${LOCAL_URL}/desklink.v1.LocalService/SetFixedPassword`, JSON.stringify({ password: 'Passw0rdLong' }), { headers: LOCAL_HEADERS });
	const clearResponse = http.post(`${LOCAL_URL}/desklink.v1.LocalService/ClearFixedPassword`, '{}', { headers: LOCAL_HEADERS });

	check(setResponse, { 'SetFixedPassword 返回 200': (reply) => reply.status === 200 });
	check(clearResponse, { 'ClearFixedPassword 返回 200': (reply) => reply.status === 200 });
}

export function requestSessionWithWrongCode() {
	const response = http.post(
		`${REMOTE_URL}/desklink.v1.SessionService/RequestSession`,
		JSON.stringify({ clientId: 'stress-code', clientName: 'stress', authMethod: 'AUTH_METHOD_TEMPORARY_CODE', credential: 'wrong' }),
		{ headers: JSON_HEADERS, responseCallback: http.expectedStatuses(401, 429) },
	);

	check(response, { '错误连接码被拒绝为 401 或 429': (reply) => reply.status === 401 || reply.status === 429 });
}
