/**
 * 文件类型识别、大小格式化与模拟上传
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import type { FileKind } from "@/types";

const EXTENSIONS_BY_KIND: Record<Exclude<FileKind, "other">, string[]> = {
	image: ["png", "jpg", "jpeg", "gif", "webp", "svg", "avif", "bmp"],
	pdf: ["pdf"],
	video: ["mp4", "webm", "mov", "m4v", "ogv"],
	audio: ["mp3", "wav", "ogg", "m4a", "flac", "aac"],
	text: ["txt", "md", "json", "js", "ts", "css", "html", "csv", "log", "xml", "yml", "yaml", "vue", "jsx", "tsx"],
	doc: ["doc", "docx", "pages", "rtf"],
	sheet: ["xls", "xlsx", "numbers"],
	slide: ["ppt", "pptx", "key"],
	zip: ["zip", "rar", "7z", "tar", "gz"],
};

export const FILE_KIND_LABELS: Record<FileKind, string> = {
	image: "图片",
	pdf: "PDF",
	video: "视频",
	audio: "音频",
	text: "文本",
	doc: "文档",
	sheet: "表格",
	slide: "演示",
	zip: "压缩包",
	other: "文件",
};

const PREVIEWABLE_KINDS: FileKind[] = ["image", "pdf", "video", "audio", "text"];

const EXTENSION_LABEL_LENGTH = 4;

const BYTES_PER_KB = 1024;

const BYTES_PER_MB = 1048576;

const SIZE_DECIMALS = 1;

const UPLOAD_TICK_MS = 140;

const UPLOAD_MIN_STEP = 6;

const UPLOAD_RANDOM_STEP = 16;

const UPLOAD_SETTLE_MS = 180;

const FULL_PERCENT = 100;

/**
 * 读取文件扩展名（小写，不含点）
 * @param name 文件名
 */
export function getExtension(name: string = ""): string {
	if (!name.includes(".")) {
		return "";
	}

	return (name.split(".").pop() || "").toLowerCase();
}

/**
 * 根据文件名与 MIME 类型判断文件类别
 * @param name 文件名
 * @param mime MIME 类型
 */
export function getFileKind(name: string = "", mime: string = ""): FileKind {
	const extension = getExtension(name);

	for (const [kind, extensions] of Object.entries(EXTENSIONS_BY_KIND)) {
		if (extensions.includes(extension)) {
			return kind as FileKind;
		}
	}

	if (mime.startsWith("image/")) {
		return "image";
	}

	if (mime.startsWith("video/")) {
		return "video";
	}

	if (mime.startsWith("audio/")) {
		return "audio";
	}

	if (mime.startsWith("text/") || mime.includes("json")) {
		return "text";
	}

	if (mime.includes("pdf")) {
		return "pdf";
	}

	return "other";
}

/**
 * 判断文件类别是否支持在线预览
 * @param kind 文件类别
 */
export function isPreviewable(kind: FileKind): boolean {
	return PREVIEWABLE_KINDS.includes(kind);
}

/**
 * 获取扩展名缩写标签，最多 4 个字符
 * @param name 文件名
 */
export function getExtensionLabel(name: string): string {
	return (getExtension(name) || "file").slice(0, EXTENSION_LABEL_LENGTH).toUpperCase();
}

/**
 * 将字节数格式化为 B / KB / MB
 * @param bytes 字节数
 */
export function formatFileSize(bytes: number | null | undefined): string {
	if (bytes === null || bytes === undefined) {
		return "";
	}

	if (bytes < BYTES_PER_KB) {
		return `${bytes} B`;
	}

	if (bytes < BYTES_PER_MB) {
		return `${(bytes / BYTES_PER_KB).toFixed(SIZE_DECIMALS)} KB`;
	}

	return `${(bytes / BYTES_PER_MB).toFixed(SIZE_DECIMALS)} MB`;
}

/**
 * 模拟上传进度，用于没有提供上传请求函数的场景
 * @param onProgress 进度回调，参数为 0-100
 */
export function simulateUpload(onProgress: (percent: number) => void): Promise<void> {
	return new Promise((resolve) => {
		let percent = 0;
		const timer = setInterval(() => {
			percent = Math.min(FULL_PERCENT, percent + UPLOAD_MIN_STEP + Math.random() * UPLOAD_RANDOM_STEP);
			onProgress(percent);

			if (percent >= FULL_PERCENT) {
				clearInterval(timer);
				setTimeout(resolve, UPLOAD_SETTLE_MS);
			}
		}, UPLOAD_TICK_MS);
	});
}
