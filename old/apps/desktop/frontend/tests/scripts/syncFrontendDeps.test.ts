/**
 * 前端依赖同步脚本按锁文件摘要决定是否重新安装的测试
 * 创建日期：2026-12-06
 * 修改日期：2026-12-08
 */
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

const SCRIPT_PATH = resolve(__dirname, "../../../../../scripts/sync-frontend-deps.sh");

const LOCK_CONTENT = "{\"lockfileVersion\": 3}\n";

const STAMP_NAME = ".desklink-lock-sha256";

const SCRIPT_TEST_TIMEOUT_MS = 30000;

let workDir: string;

let frontendDir: string;

let fakeBinDir: string;

let npmLogPath: string;

/**
 * 在假 npm 目录中写入可执行的 npm 脚本，记录调用并按需失败
 * @param exitCode 假 npm 的退出码
 */
function installFakeNpm(exitCode: number): void {
	const npmPath = join(fakeBinDir, "npm");

	writeFileSync(npmPath, `#!/usr/bin/env bash\necho "$PWD $*" >> "${npmLogPath}"\nexit ${exitCode}\n`);
	chmodSync(npmPath, 0o755);
}

/**
 * 以假 npm 优先的环境执行同步脚本
 */
function runSync(): { status: number | null; stdout: string } {
	const result = spawnSync("bash", [SCRIPT_PATH, frontendDir], {
		encoding: "utf8",
		env: {
			...process.env,
			PATH: `${fakeBinDir}:${process.env.PATH ?? ""}`,
		},
	});

	return {
		status: result.status,
		stdout: result.stdout,
	};
}

/**
 * 读取假 npm 的调用记录，没有调用时返回空数组
 */
function readNpmCalls(): string[] {
	if (!existsSync(npmLogPath)) {
		return [];
	}

	const lines: string[] = [];

	for (const line of readFileSync(npmLogPath, "utf8").split("\n")) {
		if (line !== "") {
			lines.push(line);
		}
	}

	return lines;
}

/**
 * 计算测试锁文件内容的 SHA-256
 */
function computeLockHash(): string {
	return createHash("sha256").update(LOCK_CONTENT).digest("hex");
}

beforeEach(() => {
	workDir = realpathSync(mkdtempSync(join(tmpdir(), "sync-deps-")));
	frontendDir = join(workDir, "frontend");
	fakeBinDir = join(workDir, "bin");
	npmLogPath = join(workDir, "npm.log");
	mkdirSync(frontendDir);
	mkdirSync(fakeBinDir);
	writeFileSync(join(frontendDir, "package-lock.json"), LOCK_CONTENT);
	installFakeNpm(0);
});

afterEach(() => {
	rmSync(workDir, {
		force: true,
		recursive: true,
	});
});

describe("sync-frontend-deps.sh", { timeout: SCRIPT_TEST_TIMEOUT_MS }, () => {
	it("node_modules 不存在时执行 npm ci 并写入摘要", () => {
		const result = runSync();

		expect(result.status).toBe(0);
		expect(readNpmCalls()).toHaveLength(1);
		expect(readNpmCalls()[0]).toContain("ci --no-audit --no-fund");
		expect(readFileSync(join(frontendDir, "node_modules", STAMP_NAME), "utf8").trim()).toBe(computeLockHash());
	});

	it("npm ci 在前端目录内执行", () => {
		runSync();

		expect(readNpmCalls()[0]).toContain(`${frontendDir} ci`);
	});

	it("摘要不一致时重新安装并更新摘要", () => {
		mkdirSync(join(frontendDir, "node_modules"));
		writeFileSync(join(frontendDir, "node_modules", STAMP_NAME), "stale-hash\n");

		const result = runSync();

		expect(result.status).toBe(0);
		expect(readNpmCalls()).toHaveLength(1);
		expect(readFileSync(join(frontendDir, "node_modules", STAMP_NAME), "utf8").trim()).toBe(computeLockHash());
	});

	it("node_modules 存在但没有摘要文件时重新安装", () => {
		mkdirSync(join(frontendDir, "node_modules"));

		runSync();

		expect(readNpmCalls()).toHaveLength(1);
	});

	it("摘要一致时跳过安装", () => {
		mkdirSync(join(frontendDir, "node_modules"));
		writeFileSync(join(frontendDir, "node_modules", STAMP_NAME), `${computeLockHash()}\n`);

		const result = runSync();

		expect(result.status).toBe(0);
		expect(readNpmCalls()).toHaveLength(0);
	});

	it("npm ci 失败时以非零退出且不写入摘要", () => {
		installFakeNpm(1);
		mkdirSync(join(frontendDir, "node_modules"));
		writeFileSync(join(frontendDir, "node_modules", STAMP_NAME), "stale-hash\n");

		const result = runSync();

		expect(result.status).not.toBe(0);
		expect(readFileSync(join(frontendDir, "node_modules", STAMP_NAME), "utf8").trim()).toBe("stale-hash");
	});

	it("锁文件内容变化后下一次执行再次触发安装", () => {
		mkdirSync(join(frontendDir, "node_modules"));
		writeFileSync(join(frontendDir, "node_modules", STAMP_NAME), `${computeLockHash()}\n`);
		writeFileSync(join(frontendDir, "package-lock.json"), "{\"lockfileVersion\": 3, \"changed\": true}\n");

		runSync();

		expect(readNpmCalls()).toHaveLength(1);
	});
});
