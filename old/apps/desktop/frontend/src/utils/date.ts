/**
 * 日期与时间的格式化、解析和日历网格计算
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

export interface TimeValue {
	hour: number;
	minute: number;
	second: number;
}

export interface DateRange {
	start: Date;
	end: Date;
}

export type RangeShortcut = "last7" | "last30" | "thisMonth" | "lastMonth";

const DATE_PATTERN = /^(\d{4})-(\d{1,2})-(\d{1,2})$/;

const PAD_LENGTH = 2;

const CALENDAR_CELLS = 42;

const WEEK_DAYS = 7;

const SUNDAY_OFFSET = 6;

const LAST_7_DAYS_OFFSET = -6;

const LAST_30_DAYS_OFFSET = -29;

const HOURS_PER_DAY = 24;

const MINUTES_PER_HOUR = 60;

/**
 * 数字补零到两位
 * @param value 数字
 */
export function padNumber(value: number): string {
	return String(value).padStart(PAD_LENGTH, "0");
}

/**
 * 将日期格式化为 YYYY-MM-DD，空值返回空字符串
 * @param date 日期
 */
export function formatDate(date: Date | null | undefined): string {
	if (!date) {
		return "";
	}

	return `${date.getFullYear()}-${padNumber(date.getMonth() + 1)}-${padNumber(date.getDate())}`;
}

/**
 * 解析 YYYY-MM-DD 字符串，格式不合法时返回 null
 * @param value 日期字符串
 */
export function parseDate(value: string | null | undefined): Date | null {
	const match = DATE_PATTERN.exec((value || "").trim());

	if (!match) {
		return null;
	}

	const year = Number(match[1]);
	const monthIndex = Number(match[2]) - 1;
	const day = Number(match[3]);
	const date = new Date(year, monthIndex, day);

	if (date.getMonth() !== monthIndex || date.getDate() !== day) {
		return null;
	}

	return date;
}

/**
 * 获取今天零点的日期
 * @param now 当前时间，便于测试注入
 */
export function getToday(now: Date = new Date()): Date {
	return new Date(now.getFullYear(), now.getMonth(), now.getDate());
}

/**
 * 计算偏移若干天后的日期
 * @param date 基准日期
 * @param days 偏移天数，可为负数
 */
export function addDays(date: Date, days: number): Date {
	return new Date(date.getFullYear(), date.getMonth(), date.getDate() + days);
}

/**
 * 计算偏移若干月后的当月第一天
 * @param year 年份
 * @param monthIndex 月份索引，从 0 开始
 * @param offset 偏移月数
 */
export function shiftMonth(year: number, monthIndex: number, offset: number): Date {
	return new Date(year, monthIndex + offset, 1);
}

/**
 * 组装以周一开头的 6 x 7 日历格子
 * @param year 年份
 * @param monthIndex 月份索引，从 0 开始
 */
export function buildMonthGrid(year: number, monthIndex: number): Date[] {
	const firstDay = new Date(year, monthIndex, 1);
	const leadingDays = (firstDay.getDay() + SUNDAY_OFFSET) % WEEK_DAYS;
	const cells: Date[] = [];

	for (let cellIndex = 0; cellIndex < CALENDAR_CELLS; cellIndex++) {
		cells.push(new Date(year, monthIndex, 1 - leadingDays + cellIndex));
	}

	return cells;
}

/**
 * 计算日期范围快捷项对应的起止日期
 * @param shortcut 快捷项
 * @param today 今天
 */
export function getRangeShortcut(shortcut: RangeShortcut, today: Date = getToday()): DateRange {
	if (shortcut === "thisMonth") {
		return {
			start: new Date(today.getFullYear(), today.getMonth(), 1),
			end: today,
		};
	}

	if (shortcut === "lastMonth") {
		return {
			start: new Date(today.getFullYear(), today.getMonth() - 1, 1),
			end: new Date(today.getFullYear(), today.getMonth(), 0),
		};
	}

	const offset = shortcut === "last7" ? LAST_7_DAYS_OFFSET : LAST_30_DAYS_OFFSET;

	return {
		start: addDays(today, offset),
		end: today,
	};
}

/**
 * 解析 HH:mm[:ss] 字符串，缺失部分按 0 处理
 * @param value 时间字符串
 */
export function parseTime(value: string | null | undefined): TimeValue | null {
	if (!value || !value.trim()) {
		return null;
	}

	const parts = value.trim().split(":");
	const hour = Number(parts[0]) || 0;
	const minute = Number(parts[1]) || 0;
	const second = Number(parts[2]) || 0;

	if (hour >= HOURS_PER_DAY || minute >= MINUTES_PER_HOUR || second >= MINUTES_PER_HOUR) {
		return null;
	}

	return {
		hour,
		minute,
		second,
	};
}

/**
 * 将时间格式化为 HH:mm 或 HH:mm:ss
 * @param time 时间
 * @param hasSeconds 是否包含秒
 */
export function formatTime(time: TimeValue, hasSeconds: boolean = false): string {
	const base = `${padNumber(time.hour)}:${padNumber(time.minute)}`;

	if (!hasSeconds) {
		return base;
	}

	return `${base}:${padNumber(time.second)}`;
}

/**
 * 获取当前时间并将分钟向下对齐到步长
 * @param step 分钟步长
 * @param now 当前时间
 */
export function getAlignedNow(step: number, now: Date = new Date()): TimeValue {
	const safeStep = Math.max(1, step);

	return {
		hour: now.getHours(),
		minute: now.getMinutes() - (now.getMinutes() % safeStep),
		second: now.getSeconds(),
	};
}
