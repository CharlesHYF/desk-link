/**
 * 在指定位置喷出彩纸的画布动画
 * 创建日期：2026-10-13
 * 修改日期：2026-12-04
 */
import { getMotionSpeed } from "@/utils/dom";

interface ConfettiPiece {
	x: number;
	y: number;
	velocityX: number;
	velocityY: number;
	rotation: number;
	spin: number;
	width: number;
	height: number;
	color: string;
}

const DEFAULT_COUNT = 70;

const CHART_COLOR_VARIABLES = ["--ch-chart-1", "--ch-chart-2", "--ch-chart-3", "--ch-chart-4", "--ch-chart-5"];

const FALLBACK_COLOR = "#0168ef";

const SPREAD_ANGLE = 2.2;

const MIN_SPEED = 6;

const RANDOM_SPEED = 7;

const MAX_SPIN = 0.4;

const MIN_WIDTH = 5;

const RANDOM_WIDTH = 5;

const MIN_HEIGHT = 3;

const RANDOM_HEIGHT = 4;

const GRAVITY = 0.28;

const AIR_DRAG = 0.985;

const LIFE_MS = 1600;

const HALF = 0.5;

const FULL_TURN = Math.PI * 2;

/**
 * 读取图表主题色作为彩纸配色
 */
function readConfettiColors(): string[] {
	const style = getComputedStyle(document.documentElement);
	const colors: string[] = [];

	for (const variable of CHART_COLOR_VARIABLES) {
		colors.push(style.getPropertyValue(variable).trim() || FALLBACK_COLOR);
	}

	return colors;
}

/**
 * 生成一批随机方向与颜色的彩纸
 * @param originX 喷出点横坐标
 * @param originY 喷出点纵坐标
 * @param count 数量
 * @param colors 可选颜色
 */
function createPieces(originX: number, originY: number, count: number, colors: string[]): ConfettiPiece[] {
	const pieces: ConfettiPiece[] = [];

	for (let index = 0; index < count; index++) {
		const angle = -Math.PI * HALF + (Math.random() - HALF) * SPREAD_ANGLE;
		const speed = MIN_SPEED + Math.random() * RANDOM_SPEED;
		pieces.push({
			x: originX,
			y: originY,
			velocityX: Math.cos(angle) * speed,
			velocityY: Math.sin(angle) * speed,
			rotation: Math.random() * FULL_TURN,
			spin: (Math.random() - HALF) * MAX_SPIN,
			width: MIN_WIDTH + Math.random() * RANDOM_WIDTH,
			height: MIN_HEIGHT + Math.random() * RANDOM_HEIGHT,
			color: colors[Math.floor(Math.random() * colors.length)],
		});
	}

	return pieces;
}

/**
 * 从指定视口坐标喷出彩纸，关闭动效或不支持画布时跳过
 * @param originX 喷出点横坐标
 * @param originY 喷出点纵坐标
 * @param count 彩纸数量
 */
export function launchConfetti(originX: number, originY: number, count: number = DEFAULT_COUNT): void {
	if (!getMotionSpeed() || typeof requestAnimationFrame === "undefined") {
		return;
	}

	const canvas = document.createElement("canvas");
	let context: CanvasRenderingContext2D | null = null;

	try {
		context = canvas.getContext("2d");
	} catch {
		context = null;
	}

	if (!context) {
		return;
	}

	const pixelRatio = window.devicePixelRatio || 1;
	const viewportWidth = window.innerWidth;
	const viewportHeight = window.innerHeight;
	canvas.className = "ch-confetti";
	canvas.width = viewportWidth * pixelRatio;
	canvas.height = viewportHeight * pixelRatio;
	document.body.appendChild(canvas);
	context.scale(pixelRatio, pixelRatio);
	const pieces = createPieces(originX, originY, count, readConfettiColors());
	const startTime = performance.now();
	const drawingContext = context;

	const drawFrame = (time: number): void => {
		const progress = (time - startTime) / LIFE_MS;
		drawingContext.clearRect(0, 0, viewportWidth, viewportHeight);

		for (const piece of pieces) {
			piece.velocityY += GRAVITY;
			piece.velocityX *= AIR_DRAG;
			piece.x += piece.velocityX;
			piece.y += piece.velocityY;
			piece.rotation += piece.spin;
			drawingContext.save();
			drawingContext.globalAlpha = Math.max(0, 1 - progress);
			drawingContext.translate(piece.x, piece.y);
			drawingContext.rotate(piece.rotation);
			drawingContext.fillStyle = piece.color;
			drawingContext.fillRect(-piece.width * HALF, -piece.height * HALF, piece.width, piece.height * Math.abs(Math.cos(piece.rotation * 2)));
			drawingContext.restore();
		}

		if (progress < 1) {
			requestAnimationFrame(drawFrame);

			return;
		}

		canvas.remove();
	};

	requestAnimationFrame(drawFrame);
}
