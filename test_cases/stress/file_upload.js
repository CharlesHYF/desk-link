/**
 * desk-link 文件上传接口（FileService.PrepareUpload 与 Upload）的 k6 压测脚本，经 gRPC 协议明文 HTTP/2 调用
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */

import grpc from 'k6/net/grpc';
import encoding from 'k6/encoding';
import { check, sleep } from 'k6';
import { Counter, Rate, Trend } from 'k6/metrics';

const REMOTE_ADDR = __ENV.REMOTE_ADDR;
const PROTO_DIR = __ENV.PROTO_DIR;
const CHUNK_BYTES = 256 * 1024;
const CHUNKS_PER_FILE = 16;
const FILE_BYTES = CHUNK_BYTES * CHUNKS_PER_FILE;
const UPLOAD_VUS = 4;
const FILES_PER_VU = 25;
const HEARTBEAT_SECONDS = 5;
const TOKEN_HEADER = 'x-desklink-session-token';

const client = new grpc.Client();
const CHUNK_BASE64 = encoding.b64encode(new Uint8Array(CHUNK_BYTES).buffer);

client.load([PROTO_DIR], 'desklink/v1/session.proto', 'desklink/v1/file.proto');

const uploadDuration = new Trend('upload_duration_ms', true);
const uploadThroughput = new Trend('upload_throughput_mib_s');
const uploadFailed = new Rate('upload_failed');
const uploadedBytes = new Counter('uploaded_bytes');

export const options = {
	scenarios: {
		upload: {
			executor: 'per-vu-iterations',
			vus: UPLOAD_VUS,
			iterations: FILES_PER_VU,
			maxDuration: '60s',
			exec: 'uploadFile',
		},
		heartbeat: {
			executor: 'constant-vus',
			vus: 1,
			duration: '20s',
			exec: 'sendHeartbeat',
		},
	},
	thresholds: {
		'grpc_req_duration{method:PrepareUpload}': ['p(95)<100'],
		upload_duration_ms: ['p(95)<3000'],
		upload_throughput_mib_s: ['p(5)>2'],
		upload_failed: ['rate<0.01'],
		checks: ['rate>0.99'],
	},
};

export function setup() {
	client.connect(REMOTE_ADDR, { plaintext: true });

	const response = client.invoke('desklink.v1.SessionService/RequestSession', {
		clientId: 'stress-upload',
		clientName: 'stress',
		authMethod: 'AUTH_METHOD_SAME_ACCOUNT',
	});

	check(response, { 'RequestSession 成功': (reply) => reply.status === grpc.StatusOK });
	client.close();

	return { sessionId: response.message.sessionId, sessionToken: response.message.sessionToken };
}

export function uploadFile(session) {
	client.connect(REMOTE_ADDR, { plaintext: true });

	const params = { metadata: { [TOKEN_HEADER]: session.sessionToken } };
	const prepared = client.invoke('desklink.v1.FileService/PrepareUpload', {
		sessionId: session.sessionId,
		fileCount: 1,
		totalBytes: FILE_BYTES,
	}, params);
	const isPrepared = check(prepared, {
		'PrepareUpload 成功': (reply) => reply.status === grpc.StatusOK,
		'PrepareUpload 返回 transfer_id': (reply) => !!reply.message && reply.message.transferId.length > 0,
	});

	if (!isPrepared) {
		uploadFailed.add(true);
		client.close();

		return;
	}

	const startedAt = Date.now();
	const stream = new grpc.Stream(client, 'desklink.v1.FileService/Upload', params);
	let isSucceeded = false;

	stream.on('data', (reply) => {
		isSucceeded = check(reply, { 'Upload 返回保存路径': (message) => message.savedPath.length > 0 });
	});
	stream.on('error', () => {
		isSucceeded = false;
	});
	stream.on('end', () => {
		const elapsedMs = Date.now() - startedAt;

		uploadFailed.add(!isSucceeded);
		client.close();

		if (!isSucceeded) {
			return;
		}

		uploadDuration.add(elapsedMs);
		uploadThroughput.add((FILE_BYTES / (1024 * 1024)) / (Math.max(elapsedMs, 1) / 1000));
		uploadedBytes.add(FILE_BYTES);
	});

	stream.write({
		fileInfo: {
			relativePath: `vu${__VU}-iter${__ITER}.bin`,
			sizeBytes: FILE_BYTES,
			transferId: prepared.message.transferId,
		},
	});

	for (let index = 0; index < CHUNKS_PER_FILE; index++) {
		stream.write({ chunk: CHUNK_BASE64 });
	}

	stream.end();
}

export function sendHeartbeat(session) {
	client.connect(REMOTE_ADDR, { plaintext: true });

	const response = client.invoke('desklink.v1.SessionService/Heartbeat', { sessionId: session.sessionId }, {
		metadata: { [TOKEN_HEADER]: session.sessionToken },
	});

	check(response, { 'Heartbeat 成功': (reply) => reply.status === grpc.StatusOK });
	client.close();
	sleep(HEARTBEAT_SECONDS);
}

export function teardown(session) {
	client.connect(REMOTE_ADDR, { plaintext: true });
	client.invoke('desklink.v1.SessionService/EndSession', { sessionId: session.sessionId }, {
		metadata: { [TOKEN_HEADER]: session.sessionToken },
	});
	client.close();
}
