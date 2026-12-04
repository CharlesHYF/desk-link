/**
 * Vue 版展示页的构建、开发服务与测试配置
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import { fileURLToPath, URL } from "node:url";

import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vitest/config";

import type { NodeTransform, TemplateChildNode, TextNode } from "@vue/compiler-core";

const DEV_SERVER_PORT = 5173;

const ROOT_NODE_TYPE = 0;

const ELEMENT_NODE_TYPE = 1;

const TEXT_NODE_TYPE = 2;

const RAW_TEXT_TAGS = new Set(["pre", "textarea"]);

/**
 * 按 JSX 规则修剪一段模板文字：去掉含换行的首尾空白，行与行之间用一个空格连接
 * @param text 模板中的原始文字
 * @return 修剪后的文字，整段只有空白时返回空字符串
 */
function trimJsxText(text: string): string {
	const lines = text.split(/\r\n|\n|\r/);
	let lastContentIndex = -1;
	let result = "";

	for (const [lineIndex, line] of lines.entries()) {
		if (/[^ \t]/.test(line)) {
			lastContentIndex = lineIndex;
		}
	}

	for (const [lineIndex, line] of lines.entries()) {
		let trimmed = line.replace(/\t/g, " ");

		if (lineIndex !== 0) {
			trimmed = trimmed.replace(/^ +/, "");
		}

		if (lineIndex !== lines.length - 1) {
			trimmed = trimmed.replace(/ +$/, "");
		}

		if (trimmed === "") {
			continue;
		}

		result += lineIndex === lastContentIndex ? trimmed : `${trimmed} `;
	}

	return result;
}

/**
 * 按 JSX 规则处理元素子节点中的模板文字，使 Vue 模板的空白渲染与 React 一致
 * @param node 模板节点
 */
const trimTemplateWhitespace: NodeTransform = (node) => {
	if (node.type !== ROOT_NODE_TYPE && node.type !== ELEMENT_NODE_TYPE) {
		return;
	}

	if (node.type === ELEMENT_NODE_TYPE && RAW_TEXT_TAGS.has(node.tag)) {
		return;
	}

	const children: TemplateChildNode[] = [];

	for (const child of node.children) {
		if (child.type !== TEXT_NODE_TYPE) {
			children.push(child);
			continue;
		}

		const textNode = child as TextNode;

		// 解析阶段已把元素之间的纯空白替换为一个空格，需读取原始源码判断是否含换行
		const content = trimJsxText(/^\s*$/.test(textNode.content) ? textNode.loc.source : textNode.content);

		if (content !== "") {
			textNode.content = content;
			children.push(textNode);
		}
	}

	node.children.splice(0, node.children.length, ...children);
};

export default defineConfig({
	plugins: [
		vue({
			template: {
				compilerOptions: {
					whitespace: "preserve",
					nodeTransforms: [
						trimTemplateWhitespace,
					],
				},
			},
		}),
	],
	resolve: {
		alias: {
			"@": fileURLToPath(new URL("./src", import.meta.url)),
		},
	},
	server: {
		port: DEV_SERVER_PORT,
		strictPort: true,
	},
	test: {
		environment: "jsdom",
		include: [
			"tests/**/*.test.ts",
		],
		setupFiles: [
			"tests/setup.ts",
		],
	},
});
