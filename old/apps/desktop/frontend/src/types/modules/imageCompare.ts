/**
 * 定义图片对比的图像来源、位置参数与变更事件
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
export interface ChCompareImage {
	src: string;
	alt?: string;
}

export interface ChImageCompareOptions {
	before?: ChCompareImage;
	after?: ChCompareImage;
	value?: number;
	defaultValue?: number;
	direction?: "horizontal" | "vertical";
	beforeLabel?: string;
	afterLabel?: string;
	hover?: boolean;
	aspectRatio?: string;
	onChange?: (value: number) => void;
	onChangeEnd?: (value: number) => void;
}
