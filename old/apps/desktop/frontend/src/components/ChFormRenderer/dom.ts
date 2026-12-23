/**
 * 创建低代码表单的布局元素
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
export function createElement<K extends keyof HTMLElementTagNameMap>(
	tag: K,
	className = "",
	text = "",
): HTMLElementTagNameMap[K] {
	const element = document.createElement(tag);
	element.className = className;
	element.textContent = text;

	return element;
}
