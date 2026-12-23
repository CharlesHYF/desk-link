/**
 * 桌面前端 Lint 规则，承接 charles-coding 里 Prettier 管不到的排版与约束
 * 创建日期：2026-09-21
 * 修改日期：2026-12-04
 */
import pluginVue from "eslint-plugin-vue";
import tseslint from "typescript-eslint";

export default [
	{
		ignores: [
			"dist/**",
			"node_modules/**",
		],
	},

	tseslint.configs.base,

	...pluginVue.configs["flat/base"],

	{
		files: [
			"**/*.vue",
		],
		languageOptions: {
			parserOptions: {
				parser: tseslint.parser,
			},
		},
	},

	{
		files: [
			"**/*.{js,jsx,ts,tsx,vue}",
		],
		rules: {
			"padding-line-between-statements": [
				"error",
				{
					blankLine: "always",
					prev: "*",
					next: "return",
				},
			],
			"lines-between-class-members": [
				"error",
				"always",
			],
			"object-curly-newline": [
				"error",
				{
					multiline: true,
					consistent: true,
				},
			],
			// 常量按需提取，数字是否需要具名由 review 判断，lint 不拦截
			"no-magic-numbers": "off",
			"no-nested-ternary": "error",
			"no-var": "error",
			eqeqeq: [
				"error",
				"always",
			],
		},
	},

	// CH UI 组件库来自 ch-template，其中的嵌套三元在模板侧改写后再同步，DeskLink 自己的代码不豁免
	{
		files: [
			"src/components/Ch*/**",
			"src/utils/diagram/**",
			"src/utils/lowcode/**",
		],
		rules: {
			"no-nested-ternary": "off",
		},
	},
];
