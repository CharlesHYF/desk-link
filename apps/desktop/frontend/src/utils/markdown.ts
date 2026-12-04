/**
 * 先转义再解析的安全 Markdown 渲染器与代码高亮
 * 创建日期：2026-10-13
 * 修改日期：2026-10-14
 */
import { ICONS } from "@/utils/icons";
import { detectLanguage } from "@/utils/language";

import type { CodeDiffChange, CodeDiffLine, CodeDiffResult, CodeToken } from "@/types";

interface FenceInfo {
	marker: string;
	rest: string;
}

interface ListEntry {
	text: string;
	nested: string;
}

interface ParseResult {
	html: string;
	nextIndex: number;
}

interface FenceResult extends ParseResult {
	isEmptyUnclosed: boolean;
}

interface DiffStep {
	change: CodeDiffChange;
	leftIndex: number;
	rightIndex: number;
}

const HASH_COMMENT_LANGUAGES = /^(py|python|sh|bash|shell|zsh|yaml|yml|rb|ruby|toml)$/i;

const HASH_TOKEN_PATTERN = /(#.*$)|("(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*')|\b(def|return|if|else|elif|for|while|import|from|class|True|False|None|in|and|or|not|echo|export|try|except|with|as)\b|\b(\d+(?:\.\d+)?)\b/gm;

const C_TOKEN_PATTERN = /(\/\/.*$|\/\*[\s\S]*?\*\/|<!--[\s\S]*?-->)|("(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|`(?:\\.|[^`\\])*`)|\b(const|let|var|function|return|if|else|for|while|import|from|export|default|class|new|await|async|true|false|null|undefined|this|type|interface|extends|try|catch|throw|in|of|func|package|struct|defer|go|chan|map|range|nil|fn|mut|impl|pub|public|private|static|void|int|string|bool|select|where)\b|\b(\d+(?:\.\d+)?)\b/gm;

const SAFE_URL_PATTERN = /^(https?:|mailto:|#|\/|\.\/|blob:)/i;

const FENCE_OPEN_PATTERN = /^\s*(`{3,}|~{3,})(.*)$/;

const FENCE_LANGUAGE_ONLY_PATTERN = /^\s*([\w+#.-]*)\s*$/;

const HEADING_PATTERN = /^(#{1,6})\s+(.*)$/;

const RULE_PATTERN = /^\s*([-*_])(\s*\1){2,}\s*$/;

const QUOTE_PATTERN = /^\s*>/;

const LIST_ITEM_PATTERN = /^(\s*)([-*+]|\d+[.)])\s+(.*)$/;

const ORDERED_MARK_PATTERN = /^\s*\d+[.)]/;

const TASK_PATTERN = /^\[([ xX])\]\s+(.*)$/;

const TABLE_ROW_PATTERN = /^\s*\|.*\|\s*$/;

const TABLE_DIVIDER_PATTERN = /^\s*\|?\s*:?-{2,}/;

const CITATION_PATTERN = /\[(\d{1,2})\](?!\()/g;

const CODE_PLACEHOLDER_PATTERN = /\u0000(\d+)\u0000/g;

const FENCE_MIN_LENGTH = 3;

const LINE_DIFF_CELL_LIMIT = 250000;

const CHAR_DIFF_CELL_LIMIT = 40000;

const MARK_SIMILARITY_MIN = 0.5;

const TOKEN_COMMENT_GROUP = 1;

const TOKEN_STRING_GROUP = 2;

const TOKEN_KEYWORD_GROUP = 3;

/**
 * 转义 HTML 特殊字符
 * @param value 原始文本
 */
export function escapeHtml(value: unknown): string {
	return String(value)
		.replace(/&/g, "&amp;")
		.replace(/</g, "&lt;")
		.replace(/>/g, "&gt;")
		.replace(/"/g, "&quot;");
}

/**
 * 校验链接协议是否在白名单内
 * @param url 链接地址
 */
export function isSafeUrl(url: string): boolean {
	return SAFE_URL_PATTERN.test(url);
}

/**
 * 按语言选择注释风格，把代码切分为普通文本与带类名的高亮片段
 * @param code 代码文本
 * @param language 语言标识
 */
export function tokenizeCode(code: string, language?: string | null): CodeToken[] {
	const source = HASH_COMMENT_LANGUAGES.test(language || "") ? HASH_TOKEN_PATTERN : C_TOKEN_PATTERN;
	const pattern = new RegExp(source.source, "gm");
	const tokens: CodeToken[] = [];
	let lastIndex = 0;
	let match = pattern.exec(code);

	while (match) {
		tokens.push({
			text: code.slice(lastIndex, match.index),
			tokenClass: null,
		});
		let tokenClass = "n";

		if (match[TOKEN_COMMENT_GROUP]) {
			tokenClass = "c";
		} else if (match[TOKEN_STRING_GROUP]) {
			tokenClass = "s";
		} else if (match[TOKEN_KEYWORD_GROUP]) {
			tokenClass = "k";
		}

		tokens.push({
			text: match[0],
			tokenClass,
		});
		lastIndex = pattern.lastIndex;

		if (!match[0].length) {
			pattern.lastIndex++;
		}

		match = pattern.exec(code);
	}

	tokens.push({
		text: code.slice(lastIndex),
		tokenClass: null,
	});

	return tokens;
}

/**
 * 输出单个高亮片段的 HTML，普通文本只做转义
 * @param text 片段文本
 * @param tokenClass 高亮类名后缀
 */
function renderCodeToken(text: string, tokenClass: string | null): string {
	if (!tokenClass) {
		return escapeHtml(text);
	}

	return `<span class="tk-${tokenClass}">${escapeHtml(text)}</span>`;
}

/**
 * 按语言对代码做关键字、字符串、注释与数字着色
 * @param code 代码文本
 * @param language 语言标识
 */
export function highlightCode(code: string, language?: string | null): string {
	let output = "";

	for (const token of tokenizeCode(code, language)) {
		output += renderCodeToken(token.text, token.tokenClass);
	}

	return output;
}

/**
 * 组装带语言标签与复制按钮的代码块 HTML
 * @param code 代码文本
 * @param language 语言标识，缺省时自动推断
 */
export function buildCodeBlockHtml(code: string, language?: string | null): string {
	const resolvedLanguage = language || detectLanguage(code) || "text";

	return `<div class="ch-code"><div class="ch-code__head"><span>${escapeHtml(resolvedLanguage)}</span><button type="button" class="ch-code__copy" data-ch-copy>${ICONS.copy}<span>复制</span></button></div><pre><code>${highlightCode(code, resolvedLanguage)}</code></pre></div>`;
}

/**
 * 计算两组序列从各位置起的最长公共子序列长度表
 */
function buildLcsTable(left: string[], right: string[]): Uint32Array {
	const columnCount = right.length + 1;
	const table = new Uint32Array((left.length + 1) * columnCount);

	for (let leftIndex = left.length - 1; leftIndex >= 0; leftIndex -= 1) {
		for (let rightIndex = right.length - 1; rightIndex >= 0; rightIndex -= 1) {
			const cell = leftIndex * columnCount + rightIndex;

			if (left[leftIndex] === right[rightIndex]) {
				table[cell] = table[cell + columnCount + 1] + 1;
			} else {
				table[cell] = Math.max(table[cell + columnCount], table[cell + 1]);
			}
		}
	}

	return table;
}

/**
 * 按最长公共子序列逐项对比两组序列，超出计算上限时视为整体替换
 */
function buildDiffSteps(left: string[], right: string[], cellLimit: number): DiffStep[] {
	const steps: DiffStep[] = [];
	let leftIndex = 0;
	let rightIndex = 0;

	if (left.length * right.length <= cellLimit) {
		const table = buildLcsTable(left, right);
		const columnCount = right.length + 1;

		while (leftIndex < left.length && rightIndex < right.length) {
			if (left[leftIndex] === right[rightIndex]) {
				steps.push({
					change: "same",
					leftIndex,
					rightIndex,
				});
				leftIndex += 1;
				rightIndex += 1;
				continue;
			}

			if (table[(leftIndex + 1) * columnCount + rightIndex] >= table[leftIndex * columnCount + rightIndex + 1]) {
				steps.push({
					change: "removed",
					leftIndex,
					rightIndex,
				});
				leftIndex += 1;
			} else {
				steps.push({
					change: "added",
					leftIndex,
					rightIndex,
				});
				rightIndex += 1;
			}
		}
	}

	while (leftIndex < left.length) {
		steps.push({
			change: "removed",
			leftIndex,
			rightIndex,
		});
		leftIndex += 1;
	}

	while (rightIndex < right.length) {
		steps.push({
			change: "added",
			leftIndex,
			rightIndex,
		});
		rightIndex += 1;
	}

	return steps;
}

/**
 * 把单个字符位置并入变化片段，与上一片段相邻时直接延长
 */
function appendMark(marks: Array<[number, number]>, index: number): void {
	const lastMark = marks[marks.length - 1];

	if (lastMark && lastMark[1] === index) {
		lastMark[1] = index + 1;

		return;
	}

	marks.push([index, index + 1]);
}

/**
 * 对比同一位置被修改的删除行与新增行，记录两边各自变化的字符片段
 */
function markChangedLinePair(removedLine: CodeDiffLine, addedLine: CodeDiffLine): void {
	const steps = buildDiffSteps(removedLine.text.split(""), addedLine.text.split(""), CHAR_DIFF_CELL_LIMIT);
	const removedMarks: Array<[number, number]> = [];
	const addedMarks: Array<[number, number]> = [];
	let sameCount = 0;

	for (const step of steps) {
		if (step.change === "same") {
			sameCount += 1;
		} else if (step.change === "removed") {
			appendMark(removedMarks, step.leftIndex);
		} else {
			appendMark(addedMarks, step.rightIndex);
		}
	}

	// 两行相同字符不足一半时视为整行改写，不再单独标出片段
	if (sameCount < Math.max(removedLine.text.length, addedLine.text.length) * MARK_SIMILARITY_MIN) {
		return;
	}

	removedLine.marks = removedMarks;
	addedLine.marks = addedMarks;
}

/**
 * 逐行对比修改前后的代码，同一位置被修改的行再计算行内变化片段
 */
export function buildCodeDiff(original: string, code: string): CodeDiffResult {
	const originalLines = original.split("\n");
	const codeLines = code.split("\n");
	const lines: CodeDiffLine[] = [];
	let pendingRemovedLines: CodeDiffLine[] = [];
	let pairedCount = 0;
	let addedCount = 0;
	let removedCount = 0;

	for (const step of buildDiffSteps(originalLines, codeLines, LINE_DIFF_CELL_LIMIT)) {
		if (step.change === "same") {
			pendingRemovedLines = [];
			pairedCount = 0;
			lines.push({
				change: "same",
				text: codeLines[step.rightIndex],
				lineNumber: step.rightIndex + 1,
				marks: [],
				sourceIndex: step.rightIndex,
			});
			continue;
		}

		if (step.change === "removed") {
			// 新增行之后再出现删除行时属于新的修改段，重新配对
			if (pairedCount > 0) {
				pendingRemovedLines = [];
				pairedCount = 0;
			}

			const removedLine: CodeDiffLine = {
				change: "removed",
				text: originalLines[step.leftIndex],
				lineNumber: step.leftIndex + 1,
				marks: [],
				sourceIndex: step.leftIndex,
			};

			pendingRemovedLines.push(removedLine);
			lines.push(removedLine);
			removedCount += 1;
			continue;
		}

		const addedLine: CodeDiffLine = {
			change: "added",
			text: codeLines[step.rightIndex],
			lineNumber: step.rightIndex + 1,
			marks: [],
			sourceIndex: step.rightIndex,
		};
		const pairedLine = pendingRemovedLines[pairedCount];

		if (pairedLine) {
			pairedCount += 1;
			markChangedLinePair(pairedLine, addedLine);
		}

		lines.push(addedLine);
		addedCount += 1;
	}

	return {
		lines,
		addedCount,
		removedCount,
	};
}

/**
 * 按换行切分高亮片段，跨行的注释与字符串在每一行保留相同类名
 */
function splitTokensByLine(tokens: CodeToken[]): CodeToken[][] {
	const tokenLines: CodeToken[][] = [[]];

	for (const token of tokens) {
		const parts = token.text.split("\n");

		for (let partIndex = 0; partIndex < parts.length; partIndex += 1) {
			if (partIndex > 0) {
				tokenLines.push([]);
			}

			if (!parts[partIndex]) {
				continue;
			}

			tokenLines[tokenLines.length - 1].push({
				text: parts[partIndex],
				tokenClass: token.tokenClass,
			});
		}
	}

	return tokenLines;
}

/**
 * 输出一行的高亮 HTML，落在变化片段内的文字额外包一层标记
 */
function renderMarkedLineHtml(tokens: CodeToken[], marks: Array<[number, number]>): string {
	let html = "";
	let tokenStart = 0;

	for (const token of tokens) {
		const tokenEnd = tokenStart + token.text.length;
		let cursor = tokenStart;

		while (cursor < tokenEnd) {
			let pieceEnd = tokenEnd;
			let isMarked = false;

			for (const mark of marks) {
				if (mark[1] <= cursor) {
					continue;
				}

				isMarked = mark[0] <= cursor;
				pieceEnd = Math.min(tokenEnd, isMarked ? mark[1] : mark[0]);
				break;
			}

			const pieceHtml = renderCodeToken(token.text.slice(cursor - tokenStart, pieceEnd - tokenStart), token.tokenClass);

			html += isMarked ? `<span class="ch-code__mark">${pieceHtml}</span>` : pieceHtml;
			cursor = pieceEnd;
		}

		tokenStart = tokenEnd;
	}

	return html;
}

/**
 * 组装一行代码的 HTML，行号写在属性上，复制时只取到代码文本
 */
function renderCodeLineHtml(lineClass: string, lineNumber: number, contentHtml: string, isLastLine: boolean): string {
	const lineBreak = isLastLine ? "" : "\n";

	return `<span class="${lineClass}" data-line="${lineNumber}"><span class="ch-code__text">${contentHtml}${lineBreak}</span></span>`;
}

/**
 * 组装逐行输出的高亮代码 HTML，供行号与差异视图使用
 */
export function renderCodeLinesHtml(code: string, language?: string | null): string {
	const tokenLines = splitTokensByLine(tokenizeCode(code, language));
	let html = "";

	for (let lineIndex = 0; lineIndex < tokenLines.length; lineIndex += 1) {
		html += renderCodeLineHtml("ch-code__line", lineIndex + 1, renderMarkedLineHtml(tokenLines[lineIndex], []), lineIndex === tokenLines.length - 1);
	}

	return html;
}

/**
 * 组装统一差异视图的代码 HTML，删除行取修改前的高亮结果，其余取当前代码
 */
export function renderCodeDiffHtml(original: string, code: string, diff: CodeDiffResult, language?: string | null): string {
	const originalTokenLines = splitTokensByLine(tokenizeCode(original, language));
	const codeTokenLines = splitTokensByLine(tokenizeCode(code, language));
	let html = "";

	for (let lineIndex = 0; lineIndex < diff.lines.length; lineIndex += 1) {
		const line = diff.lines[lineIndex];
		const tokenLines = line.change === "removed" ? originalTokenLines : codeTokenLines;
		const lineClass = line.change === "same" ? "ch-code__line" : `ch-code__line is-${line.change}`;

		html += renderCodeLineHtml(lineClass, line.lineNumber, renderMarkedLineHtml(tokenLines[line.sourceIndex] || [], line.marks), lineIndex === diff.lines.length - 1);
	}

	return html;
}

/**
 * 解析行内代码片段，反引号数量需前后一致，未闭合的反引号按普通文本处理
 * @param text 行内文本
 * @param codes 收集到的代码片段
 */
function extractCodeSpans(text: string, codes: string[]): string {
	let output = "";
	let index = 0;

	while (index < text.length) {
		if (text[index] !== "`") {
			output += text[index];
			index++;
			continue;
		}

		let runEnd = index;

		while (runEnd < text.length && text[runEnd] === "`") {
			runEnd++;
		}

		const marker = text.slice(index, runEnd);
		let searchFrom = runEnd;
		let closeIndex = -1;

		while (searchFrom < text.length) {
			const found = text.indexOf(marker, searchFrom);

			if (found < 0) {
				break;
			}

			let foundEnd = found + marker.length;
			const isExactRun = text[found - 1] !== "`" && text[foundEnd] !== "`";

			if (isExactRun && found > runEnd) {
				closeIndex = found;
				break;
			}

			while (foundEnd < text.length && text[foundEnd] === "`") {
				foundEnd++;
			}

			searchFrom = foundEnd;
		}

		if (closeIndex < 0) {
			output += marker;
			index = runEnd;
			continue;
		}

		codes.push(text.slice(runEnd, closeIndex).trim());
		output += `\u0000${codes.length - 1}\u0000`;
		index = closeIndex + marker.length;
	}

	return output;
}

/**
 * 渲染行内 Markdown 语法
 * @param text 行内文本
 */
export function renderInline(text: string): string {
	const codes: string[] = [];
	const withPlaceholders = extractCodeSpans(text, codes);
	const escaped = escapeHtml(withPlaceholders)
		.replace(/!\[([^\]]*)\]\(([^)\s]+)\)/g, (whole: string, alt: string, url: string) => {
			if (!isSafeUrl(url)) {
				return whole;
			}

			return `<img src="${url}" alt="${alt}" loading="lazy">`;
		})
		.replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (_whole: string, label: string, url: string) => {
			if (!isSafeUrl(url)) {
				return label;
			}

			return `<a href="${url}" target="_blank" rel="noopener noreferrer">${label}</a>`;
		})
		.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>")
		.replace(/__([^_]+)__/g, "<strong>$1</strong>")
		.replace(/(^|[^*\w])\*([^*\s][^*]*?)\*(?!\*)/g, "$1<em>$2</em>")
		.replace(/~~([^~]+)~~/g, "<del>$1</del>")
		.replace(/==([^=]+)==/g, "<mark>$1</mark>")
		.replace(CITATION_PATTERN, "<sup class=\"ch-md__cite\">$1</sup>");

	return escaped.replace(CODE_PLACEHOLDER_PATTERN, (_whole: string, codeIndex: string) => {
		return `<code>${escapeHtml(codes[Number(codeIndex)])}</code>`;
	});
}

/**
 * 解析代码围栏起始行，同一行内已闭合的围栏视为行内代码
 * @param line 当前行
 */
function parseFenceOpen(line: string): FenceInfo | null {
	const match = FENCE_OPEN_PATTERN.exec(line);

	if (!match) {
		return null;
	}

	const marker = match[1];
	const rest = match[2];

	if (rest.includes(marker.slice(0, FENCE_MIN_LENGTH))) {
		return null;
	}

	return {
		marker,
		rest,
	};
}

/**
 * 判断一行是否为与起始围栏匹配的结束围栏
 * @param line 当前行
 * @param marker 起始围栏字符
 */
function isFenceClose(line: string, marker: string): boolean {
	const trimmed = line.trim();
	const fenceChar = marker[0];

	if (trimmed.length < marker.length) {
		return false;
	}

	for (const char of trimmed) {
		if (char !== fenceChar) {
			return false;
		}
	}

	return true;
}

/**
 * 解析代码围栏，未闭合时代码块延续到文末
 * @param lines 全部行
 * @param startIndex 起始行号
 * @param fence 起始围栏信息
 */
function parseFencedBlock(lines: string[], startIndex: number, fence: FenceInfo): FenceResult {
	const codeLines: string[] = [];
	const languageMatch = FENCE_LANGUAGE_ONLY_PATTERN.exec(fence.rest);
	let language = "";

	if (languageMatch) {
		language = languageMatch[1];
	} else {
		codeLines.push(fence.rest.trim());
	}

	let index = startIndex + 1;
	let isClosed = false;

	while (index < lines.length) {
		const line = lines[index];

		if (isFenceClose(line, fence.marker)) {
			isClosed = true;
			index++;
			break;
		}

		const trimmedEnd = line.trimEnd();

		if (trimmedEnd.endsWith(fence.marker) && !trimmedEnd.startsWith(fence.marker[0])) {
			codeLines.push(trimmedEnd.slice(0, trimmedEnd.length - fence.marker.length));
			isClosed = true;
			index++;
			break;
		}

		codeLines.push(line);
		index++;
	}

	const code = codeLines.join("\n");

	return {
		html: buildCodeBlockHtml(code, language || null),
		nextIndex: index,
		isEmptyUnclosed: !isClosed && !code.trim(),
	};
}

/**
 * 计算行首缩进宽度
 * @param line 当前行
 */
function getIndent(line: string): number {
	let width = 0;

	for (const char of line) {
		if (char !== " " && char !== "\t") {
			break;
		}

		width++;
	}

	return width;
}

/**
 * 判断行是否为表格行
 * @param line 当前行
 */
function isTableRow(line: string): boolean {
	return TABLE_ROW_PATTERN.test(line);
}

/**
 * 判断行是否开启新的块级元素
 * @param line 当前行
 */
function isBlockStart(line: string): boolean {
	return HEADING_PATTERN.test(line)
		|| parseFenceOpen(line) !== null
		|| QUOTE_PATTERN.test(line)
		|| RULE_PATTERN.test(line)
		|| LIST_ITEM_PATTERN.test(line)
		|| isTableRow(line);
}

/**
 * 解析列表，支持嵌套与任务项
 * @param lines 全部行
 * @param startIndex 起始行号
 */
function parseList(lines: string[], startIndex: number): ParseResult {
	const baseIndent = getIndent(lines[startIndex]);
	const isOrdered = ORDERED_MARK_PATTERN.test(lines[startIndex]);
	const startNumber = isOrdered ? Number.parseInt(lines[startIndex].trim(), 10) : 1;
	const entries: ListEntry[] = [];
	let index = startIndex;

	while (index < lines.length) {
		const line = lines[index];
		const match = LIST_ITEM_PATTERN.exec(line);
		const lastEntry = entries[entries.length - 1];

		if (match && match[1].length === baseIndent) {
			if (ORDERED_MARK_PATTERN.test(line) !== isOrdered) {
				break;
			}

			entries.push({
				text: match[3],
				nested: "",
			});
			index++;
			continue;
		}

		if (match && match[1].length > baseIndent && lastEntry) {
			const nested = parseList(lines, index);
			lastEntry.nested += nested.html;
			index = nested.nextIndex;
			continue;
		}

		if (!line.trim()) {
			const nextLine = lines[index + 1];
			const canContinue = nextLine !== undefined
				&& LIST_ITEM_PATTERN.test(nextLine)
				&& getIndent(nextLine) >= baseIndent
				&& (getIndent(nextLine) > baseIndent || ORDERED_MARK_PATTERN.test(nextLine) === isOrdered);

			if (canContinue) {
				index++;
				continue;
			}

			break;
		}

		if (getIndent(line) > baseIndent && lastEntry) {
			lastEntry.text += ` ${line.trim()}`;
			index++;
			continue;
		}

		break;
	}

	const tagName = isOrdered ? "ol" : "ul";
	const startAttribute = isOrdered && startNumber !== 1 ? ` start="${startNumber}"` : "";
	let itemsHtml = "";

	for (const entry of entries) {
		const taskMatch = TASK_PATTERN.exec(entry.text);

		if (taskMatch) {
			const doneClass = taskMatch[1] === " " ? "" : " is-done";
			itemsHtml += `<li class="is-task"><span class="ch-md__task${doneClass}"><i></i><span>${renderInline(taskMatch[2])}</span></span>${entry.nested}</li>`;
			continue;
		}

		itemsHtml += `<li>${renderInline(entry.text)}${entry.nested}</li>`;
	}

	return {
		html: `<${tagName}${startAttribute}>${itemsHtml}</${tagName}>`,
		nextIndex: index,
	};
}

/**
 * 拆分表格行的单元格
 * @param line 表格行
 */
function splitTableCells(line: string): string[] {
	const cells: string[] = [];

	for (const cell of line.trim().replace(/^\||\|$/g, "").split("|")) {
		cells.push(cell.trim());
	}

	return cells;
}

/**
 * 解析表格对齐方式
 * @param cell 分隔行单元格
 */
function parseAlign(cell: string): string {
	if (/^:-+:$/.test(cell)) {
		return "center";
	}

	if (/-+:$/.test(cell)) {
		return "right";
	}

	return "";
}

/**
 * 解析 GFM 表格
 * @param lines 全部行
 * @param startIndex 表头所在行号
 */
function parseTable(lines: string[], startIndex: number): ParseResult {
	const headCells = splitTableCells(lines[startIndex]);
	const aligns: string[] = [];

	for (const cell of splitTableCells(lines[startIndex + 1])) {
		aligns.push(parseAlign(cell));
	}

	const buildStyle = (columnIndex: number): string => {
		const align = aligns[columnIndex];

		return align ? ` style="text-align:${align}"` : "";
	};

	let headHtml = "";

	for (const [columnIndex, cell] of headCells.entries()) {
		headHtml += `<th${buildStyle(columnIndex)}>${renderInline(cell)}</th>`;
	}

	let bodyHtml = "";
	let index = startIndex + 2;

	while (index < lines.length && isTableRow(lines[index])) {
		let rowHtml = "";

		for (const [columnIndex, cell] of splitTableCells(lines[index]).entries()) {
			rowHtml += `<td${buildStyle(columnIndex)}>${renderInline(cell)}</td>`;
		}

		bodyHtml += `<tr>${rowHtml}</tr>`;
		index++;
	}

	return {
		html: `<div class="ch-md__table"><table><thead><tr>${headHtml}</tr></thead><tbody>${bodyHtml}</tbody></table></div>`,
		nextIndex: index,
	};
}

/**
 * 查找段落行中未在同一行闭合的代码围栏起点，找不到返回 -1
 * @param line 段落行
 */
function findInlineFenceStart(line: string): number {
	const fenceStart = line.indexOf("```");

	if (fenceStart <= 0) {
		return -1;
	}

	const afterFence = line.slice(fenceStart + FENCE_MIN_LENGTH);

	if (afterFence.includes("```")) {
		return -1;
	}

	return fenceStart;
}

/**
 * 将 Markdown 文本渲染为安全的 HTML
 * @param source Markdown 原文
 */
export function renderMarkdown(source: string | null | undefined): string {
	const lines = String(source ?? "").replace(/\r\n?/g, "\n").split("\n");
	let output = "";
	let index = 0;

	while (index < lines.length) {
		const line = lines[index];

		if (!line.trim()) {
			index++;
			continue;
		}

		const fence = parseFenceOpen(line);

		if (fence) {
			const block = parseFencedBlock(lines, index, fence);

			if (block.isEmptyUnclosed) {
				output += `<p>${escapeHtml(line.trim())}</p>`;
				index++;
				continue;
			}

			output += block.html;
			index = block.nextIndex;
			continue;
		}

		const headingMatch = HEADING_PATTERN.exec(line);

		if (headingMatch) {
			const level = headingMatch[1].length;
			output += `<h${level}>${renderInline(headingMatch[2])}</h${level}>`;
			index++;
			continue;
		}

		if (RULE_PATTERN.test(line)) {
			output += "<hr>";
			index++;
			continue;
		}

		if (QUOTE_PATTERN.test(line)) {
			const quoteLines: string[] = [];

			while (index < lines.length && QUOTE_PATTERN.test(lines[index])) {
				quoteLines.push(lines[index].replace(/^\s*>\s?/, ""));
				index++;
			}

			output += `<blockquote>${renderMarkdown(quoteLines.join("\n"))}</blockquote>`;
			continue;
		}

		if (isTableRow(line) && TABLE_DIVIDER_PATTERN.test(lines[index + 1] || "")) {
			const table = parseTable(lines, index);
			output += table.html;
			index = table.nextIndex;
			continue;
		}

		if (LIST_ITEM_PATTERN.test(line)) {
			const list = parseList(lines, index);
			output += list.html;
			index = list.nextIndex;
			continue;
		}

		const paragraphLines: string[] = [];
		let isParagraphOpen = true;

		while (isParagraphOpen) {
			const paragraphLine = lines[index];
			const fenceIndex = findInlineFenceStart(paragraphLine);

			if (fenceIndex > 0) {
				paragraphLines.push(paragraphLine.slice(0, fenceIndex));
				lines[index] = paragraphLine.slice(fenceIndex);
				break;
			}

			paragraphLines.push(paragraphLine);
			index++;
			isParagraphOpen = index < lines.length && Boolean(lines[index].trim()) && !isBlockStart(lines[index]);
		}

		const renderedLines: string[] = [];

		for (const paragraphText of paragraphLines) {
			if (paragraphText.trim()) {
				renderedLines.push(renderInline(paragraphText.trimEnd()));
			}
		}

		if (renderedLines.length) {
			output += `<p>${renderedLines.join("<br>")}</p>`;
		}
	}

	return output;
}
