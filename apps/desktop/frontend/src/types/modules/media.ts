/**
 * 日期时间、上传与图片组件使用的类型定义
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

export type UploadErrorReason = "type" | "size" | "count";

export interface UploadErrorPayload {
	file: File;
	reason: UploadErrorReason;
}

export type PickerSide = 0 | 1;
