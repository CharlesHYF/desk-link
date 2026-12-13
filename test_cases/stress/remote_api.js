/**
 * desk-link tailnet 接口与本地接口的 k6 压测脚本
 * 创建日期：2026-12-04
 * 修改日期：2026-12-12
 */

import http from 'k6/http';
import { check } from 'k6';
import encoding from 'k6/encoding';

const DISCOVERY = JSON.parse(open(__ENV.DISCOVERY_FILE));
const REMOTE_URL = `http://${__ENV.REMOTE_ADDR}`;
const LOCAL_URL = `http://${DISCOVERY.address}`;
const DURATION = '20s';

const VERIFY_CODE_PATTERN = /^[23456789ABCDEFGHJKMNPQRSTUVWXYZ]{8}$/;
const DEVICE_CODE_PATTERN = /^[1-9]\d{8}$/;
const WRONG_PROOF = encoding.b64encode('stress-wrong-proof-0123456789abc');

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
			exec: 'requestSessionWithWrongProof',
		},
		legacy_plaintext: {
			executor: 'constant-arrival-rate',
			rate: 20,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 5,
			maxVUs: 50,
			exec: 'requestSessionWithLegacyCode',
		},
		device_identity: {
			executor: 'constant-arrival-rate',
			rate: 100,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 10,
			maxVUs: 50,
			exec: 'getDeviceIdentity',
		},
		verification_mode_set: {
			executor: 'constant-arrival-rate',
			rate: 10,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 2,
			maxVUs: 10,
			exec: 'setVerificationMode',
		},
		records_list: {
			executor: 'constant-arrival-rate',
			rate: 50,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 5,
			maxVUs: 50,
			exec: 'listConnectionRecords',
		},
		records_clear: {
			executor: 'constant-arrival-rate',
			rate: 10,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 2,
			maxVUs: 20,
			exec: 'clearConnectionRecords',
		},
		lan_connect_toggle: {
			executor: 'constant-arrival-rate',
			rate: 10,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 2,
			maxVUs: 20,
			exec: 'toggleLANConnectAllowed',
		},
		privacy_mode_toggle: {
			executor: 'constant-arrival-rate',
			rate: 10,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 2,
			maxVUs: 20,
			exec: 'togglePrivacyModeEnabled',
		},
		diagnostics_export: {
			executor: 'constant-arrival-rate',
			rate: 2,
			timeUnit: '1s',
			duration: DURATION,
			preAllocatedVUs: 2,
			maxVUs: 20,
			exec: 'exportDiagnostics',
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
		'http_req_duration{scenario:legacy_plaintext}': ['p(95)<50'],
		'http_req_duration{scenario:device_identity}': ['p(95)<50'],
		'http_req_failed{scenario:device_identity}': ['rate<0.01'],
		'http_req_duration{scenario:verification_mode_set}': ['p(95)<100'],
		'http_req_failed{scenario:verification_mode_set}': ['rate<0.01'],
		'http_req_duration{scenario:records_list}': ['p(95)<50'],
		'http_req_failed{scenario:records_list}': ['rate<0.01'],
		'http_req_duration{scenario:records_clear}': ['p(95)<100'],
		'http_req_failed{scenario:records_clear}': ['rate<0.01'],
		'http_req_duration{scenario:lan_connect_toggle}': ['p(95)<100'],
		'http_req_failed{scenario:lan_connect_toggle}': ['rate<0.01'],
		'http_req_duration{scenario:privacy_mode_toggle}': ['p(95)<100'],
		'http_req_failed{scenario:privacy_mode_toggle}': ['rate<0.01'],
		'http_req_duration{scenario:diagnostics_export}': ['p(95)<1500'],
		'http_req_failed{scenario:diagnostics_export}': ['rate<0.01'],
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
		'GetConnectCodeInfo 验证码为 8 位字母和数字': (reply) => VERIFY_CODE_PATTERN.test(reply.json('temporaryCode')),
		'GetConnectCodeInfo 设备 ID 为 9 位数字': (reply) => DEVICE_CODE_PATTERN.test(reply.json('deviceCode')),
	});
}

export function refreshConnectCode() {
	const response = http.post(`${LOCAL_URL}/desklink.v1.LocalService/RefreshConnectCode`, '{}', { headers: LOCAL_HEADERS });

	check(response, {
		'RefreshConnectCode 返回 200': (reply) => reply.status === 200,
		'RefreshConnectCode 验证码为 8 位字母和数字': (reply) => VERIFY_CODE_PATTERN.test(reply.json('temporaryCode')),
	});
}

export function setAndClearFixedPassword() {
	const setResponse = http.post(`${LOCAL_URL}/desklink.v1.LocalService/SetFixedPassword`, JSON.stringify({ password: 'Passw0rdLong' }), { headers: LOCAL_HEADERS });
	const clearResponse = http.post(`${LOCAL_URL}/desklink.v1.LocalService/ClearFixedPassword`, '{}', { headers: LOCAL_HEADERS });

	check(setResponse, { 'SetFixedPassword 返回 200': (reply) => reply.status === 200 });
	check(clearResponse, { 'ClearFixedPassword 返回 200': (reply) => reply.status === 200 });
}

export function requestSessionWithWrongProof() {
	const challenge = http.post(
		`${REMOTE_URL}/desklink.v1.SessionService/CreateAuthChallenge`,
		JSON.stringify({ clientId: 'stress-code', authProtocolVersion: 2 }),
		{ headers: JSON_HEADERS, responseCallback: http.expectedStatuses(200, 429) },
	);

	check(challenge, { 'CreateAuthChallenge 返回 200 或 429': (reply) => reply.status === 200 || reply.status === 429 });

	if (challenge.status !== 200) {
		return;
	}

	const response = http.post(
		`${REMOTE_URL}/desklink.v1.SessionService/RequestSession`,
		JSON.stringify({
			clientId: 'stress-code',
			clientName: 'stress',
			authMethod: 'AUTH_METHOD_CHALLENGE_RESPONSE',
			challengeId: challenge.json('challengeId'),
			codeProof: WRONG_PROOF,
		}),
		{ headers: JSON_HEADERS, responseCallback: http.expectedStatuses(401, 429) },
	);

	check(response, { '错误校验值被拒绝为 401 或 429': (reply) => reply.status === 401 || reply.status === 429 });
}

export function requestSessionWithLegacyCode() {
	const response = http.post(
		`${REMOTE_URL}/desklink.v1.SessionService/RequestSession`,
		JSON.stringify({ clientId: 'stress-legacy', clientName: 'stress', authMethod: 'AUTH_METHOD_TEMPORARY_CODE', credential: 'wrong' }),
		{ headers: JSON_HEADERS, responseCallback: http.expectedStatuses(403) },
	);

	check(response, { '旧版明文凭据被拒绝为 403': (reply) => reply.status === 403 });
}

export function getDeviceIdentity() {
	const response = http.post(`${REMOTE_URL}/desklink.v1.SessionService/GetDeviceIdentity`, '{}', { headers: JSON_HEADERS });

	check(response, {
		'GetDeviceIdentity 返回 200': (reply) => reply.status === 200,
		'GetDeviceIdentity 设备 ID 为 9 位数字': (reply) => DEVICE_CODE_PATTERN.test(reply.json('deviceCode')),
	});
}

export function setVerificationMode() {
	const response = http.post(
		`${LOCAL_URL}/desklink.v1.LocalService/SetVerificationMode`,
		JSON.stringify({ mode: 'VERIFICATION_MODE_TEMPORARY_CODE' }),
		{ headers: LOCAL_HEADERS },
	);

	check(response, { 'SetVerificationMode 返回 200': (reply) => reply.status === 200 });
}

export function listConnectionRecords() {
	const response = http.post(`${LOCAL_URL}/desklink.v1.LocalService/ListConnectionRecords`, '{}', { headers: LOCAL_HEADERS });

	check(response, { 'ListConnectionRecords 返回 200': (reply) => reply.status === 200 });
}

export function clearConnectionRecords() {
	const response = http.post(`${LOCAL_URL}/desklink.v1.LocalService/ClearConnectionRecords`, '{}', { headers: LOCAL_HEADERS });

	check(response, { 'ClearConnectionRecords 返回 200': (reply) => reply.status === 200 });
}

export function toggleLANConnectAllowed() {
	const disable = http.post(`${LOCAL_URL}/desklink.v1.LocalService/SetLANConnectAllowed`, JSON.stringify({ isAllowed: false }), { headers: LOCAL_HEADERS });
	const enable = http.post(`${LOCAL_URL}/desklink.v1.LocalService/SetLANConnectAllowed`, JSON.stringify({ isAllowed: true }), { headers: LOCAL_HEADERS });

	check(disable, { 'SetLANConnectAllowed 关闭返回 200': (reply) => reply.status === 200 });
	check(enable, { 'SetLANConnectAllowed 开启返回 200': (reply) => reply.status === 200 });
}

export function togglePrivacyModeEnabled() {
	const enable = http.post(`${LOCAL_URL}/desklink.v1.LocalService/SetPrivacyModeEnabled`, JSON.stringify({ isEnabled: true }), { headers: LOCAL_HEADERS });
	const disable = http.post(`${LOCAL_URL}/desklink.v1.LocalService/SetPrivacyModeEnabled`, JSON.stringify({ isEnabled: false }), { headers: LOCAL_HEADERS });

	check(enable, { 'SetPrivacyModeEnabled 开启返回 200': (reply) => reply.status === 200 });
	check(disable, { 'SetPrivacyModeEnabled 关闭返回 200': (reply) => reply.status === 200 });
}

export function exportDiagnostics() {
	const response = http.post(`${LOCAL_URL}/desklink.v1.LocalService/ExportDiagnostics`, '{}', { headers: LOCAL_HEADERS });

	const isOk = check(response, {
		'ExportDiagnostics 返回 200': (reply) => reply.status === 200,
		'ExportDiagnostics 文件名符合格式': (reply) => /^desklink-diagnostics-\d{8}-\d{6}\.zip$/.test(reply.json('suggestedFileName')),
	});

	if (!isOk) {
		return;
	}

	const archive = encoding.b64decode(response.json('archive'));

	check(archive, { 'ExportDiagnostics 压缩包非空且是 zip': (bytes) => bytes.byteLength > 22 && new Uint8Array(bytes)[0] === 0x50 && new Uint8Array(bytes)[1] === 0x4b });
}
