/**
 * 根据代码文本特征推断编程语言
 * 创建日期：2026-10-13
 * 修改日期：2026-12-04
 */

interface LanguageRule {
	name: string;
	patterns: RegExp[];
}

const MIN_RULE_HITS = 2;

const CODE_LINE_RATIO = 0.4;

const MIN_CODE_LINES = 2;

const LANGUAGE_RULES: LanguageRule[] = [
	{
		name: "go",
		patterns: [
			/^package \w+/m,
			/\bfunc (\(\w+ \*?\w+\) )?\w*\(/,
			/\w+ :=/,
			/\bfmt\.\w+\(/,
			/^import \(/m,
			/\b(chan|defer|go func|struct \{|range )\b/,
			/\bnil\b/,
		],
	},

	{
		name: "rust",
		patterns: [
			/\bfn \w+\(/,
			/\blet mut\b/,
			/\w+!\(/,
			/\bimpl\b/,
			/\bpub (fn|struct)\b/,
			/::\w+/,
		],
	},

	{
		name: "python",
		patterns: [
			/^\s*def \w+\(.*\)\s*(->.*)?:\s*$/m,
			/^\s*(from [\w.]+ )?import [\w.]+(\s+as \w+)?\s*$/m,
			/^\s*class \w+(\(.*\))?:\s*$/m,
			/\bself\./,
			/\b(elif|None|True|False)\b/,
			/^\s*print\(/m,
			/^\s*(if|for|while|with|try|except)\b.*:\s*$/m,
		],
	},

	{
		name: "java",
		patterns: [
			/\bpublic (static )?(class|void|final|interface)\b/,
			/System\.out\.print/,
			/\b(private|protected) [\w<>]+ \w+\s*[;=]/,
			/@Override/,
			/\bString\[\] args\b/,
		],
	},

	{
		name: "c",
		patterns: [
			/#include\s*[<"]/,
			/\bint main\s*\(/,
			/\bprintf\(/,
			/\bstd::/,
		],
	},

	{
		name: "typescript",
		patterns: [
			/:\s*(string|number|boolean|unknown|void)\b/,
			/\binterface \w+\s*\{/,
			/\btype \w+\s*=/,
			/\bas const\b/,
			/<\w+>\(/,
		],
	},

	{
		name: "javascript",
		patterns: [
			/\b(const|let|var) \w+\s*=/,
			/=>/,
			/\bfunction\s*\w*\s*\(/,
			/console\.\w+\(/,
			/\brequire\(|\bexport (default )?|\bimport .* from ['"]/,
			/\bdocument\.|\bwindow\./,
		],
	},

	{
		name: "html",
		patterns: [
			/^\s*<!DOCTYPE/i,
			/<\/?(div|span|p|a|html|body|head|template|section|ul|li|button)(\s[^>]*)?>/i,
		],
	},

	{
		name: "css",
		patterns: [
			/^\s*[.#@]?[\w-]+[^{]*\{\s*$/m,
			/^\s*[\w-]+\s*:\s*[^;]+;\s*$/m,
			/\b(color|margin|padding|display|font-size)\s*:/,
		],
	},

	{
		name: "sql",
		patterns: [
			/\bSELECT\b[\s\S]*\bFROM\b/i,
			/\b(INSERT INTO|UPDATE \w+ SET|CREATE TABLE|DELETE FROM)\b/i,
			/\bWHERE\b/i,
		],
	},

	{
		name: "bash",
		patterns: [
			/^#!\/(usr\/)?bin\/(env )?(ba|z)?sh/m,
			/^\s*(\$ )?(npm|npx|yarn|pnpm|git|cd|ls|echo|curl|sudo|brew|docker|export)\b/m,
		],
	},

	{
		name: "yaml",
		patterns: [
			/^[\w-]+:\s*$/m,
			/^\s+- \w/m,
			/^[\w-]+: [^{};]+$/m,
		],
	},
];

const FENCE_LANGUAGE_PATTERN = /^\s*`{3,}\s*([\w+#.-]+)/;

const CODE_LIKE_LINE_PATTERN = /[;{}()=<>]\s*$|^\s{2,}\S/;

/**
 * 推断文本的编程语言，无法判断时返回 null
 * @param source 待检测的文本
 */
export function detectLanguage(source: string): string | null {
	const text = String(source || "");
	const fenceMatch = FENCE_LANGUAGE_PATTERN.exec(text);

	if (fenceMatch) {
		return fenceMatch[1].toLowerCase();
	}

	const trimmed = text.trim();

	if (!trimmed) {
		return null;
	}

	if (trimmed.startsWith("{") || trimmed.startsWith("[")) {
		try {
			JSON.parse(trimmed);

			return "json";
		} catch {
			// 非 JSON 文本继续按规则匹配
		}
	}

	let bestName: string | null = null;
	let bestScore = 0;

	for (const rule of LANGUAGE_RULES) {
		let score = 0;

		for (const pattern of rule.patterns) {
			if (pattern.test(text)) {
				score++;
			}
		}

		if (score > bestScore) {
			bestScore = score;
			bestName = rule.name;
		}
	}

	if (bestScore >= MIN_RULE_HITS) {
		return bestName;
	}

	let lineCount = 0;
	let codeLineCount = 0;

	for (const line of trimmed.split("\n")) {
		if (!line.trim()) {
			continue;
		}

		lineCount++;

		if (CODE_LIKE_LINE_PATTERN.test(line)) {
			codeLineCount++;
		}
	}

	if (bestScore === 1 && lineCount >= MIN_CODE_LINES && codeLineCount / lineCount > CODE_LINE_RATIO) {
		return bestName;
	}

	return null;
}
