/**
 * 图示公共模块的几何、外观、布局与编辑类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

/**
 * 外观：formal 为商务，sketch 为手绘
 */
export type DiagramLook = "formal" | "sketch";

export type DiagramDirection = "TB" | "LR";

export type DiagramTreeDirection = "TB" | "LR" | "RL";

export type DiagramSide = "top" | "right" | "bottom" | "left";

export type DiagramFillStyle = "hachure" | "cross-hatch" | "solid" | "none";

/**
 * 连线端点标记：无、箭头、实心三角、圆点、菱形、竖线
 */
export type DiagramArrowKind = "none" | "arrow" | "triangle" | "dot" | "diamond" | "bar";

export type DiagramRouting = "orthogonal" | "straight" | "curved";

export type DiagramStrokeWidth = "thin" | "regular" | "bold";

export type DiagramStrokeStyle = "solid" | "dashed" | "dotted";

export type DiagramFontSize = "sm" | "md" | "lg";

export type DiagramTextAlign = "left" | "center" | "right";

/**
 * 节点样式：颜色为预设色名、transparent（仅背景）或 #rrggbb
 */
export interface DiagramNodeStyle {
	stroke?: string;
	fill?: string;
	fillStyle?: "hachure" | "cross-hatch" | "solid";
	strokeWidth?: DiagramStrokeWidth;
	strokeStyle?: DiagramStrokeStyle;
	fontSize?: DiagramFontSize;
	textAlign?: DiagramTextAlign;
}

export interface DiagramEdgeStyle {
	stroke?: string;
	strokeWidth?: DiagramStrokeWidth;
	strokeStyle?: DiagramStrokeStyle;
	startArrow?: DiagramArrowKind;
	endArrow?: DiagramArrowKind;
	routing?: DiagramRouting;
}

export type DiagramNodeStyleKey = "stroke" | "fill" | "fillStyle" | "strokeWidth" | "strokeStyle" | "fontSize" | "textAlign" | "shape" | "size" | "icon" | "fromCardinality" | "toCardinality";

export type DiagramEdgeStyleKey = "stroke" | "strokeWidth" | "strokeStyle" | "startArrow" | "endArrow" | "routing" | "animated" | "reverse" | "fromCardinality" | "toCardinality" | "identifying" | "kind";

/**
 * 样式面板的声明：各图列出支持的节点与连线样式项，shapes 为可切换的形状
 */
export interface DiagramStyleSchema {
	node: DiagramNodeStyleKey[];
	edge: DiagramEdgeStyleKey[];
	shapes?: Array<{ value: string; label: string; icon: string }>;
	options?: Record<string, Array<{ value: string; label: string; icon?: string }>>;
}

/**
 * 样式面板当前选中元素的样式，用于计算各项的选中态
 */
export interface DiagramStyleSelection {
	nodes: Array<{ style: DiagramNodeStyle; shape?: string; size?: number; properties?: Record<string, string> }>;
	edges: Array<DiagramEdgeStyle & { animated?: boolean; properties?: Record<string, string> }>;
	look?: DiagramLook;
}

/**
 * 样式面板的一次修改：target 为作用对象，patch 为要写入的样式字段，reset 清除样式，reverse 反转连线，shape 切换形状
 */
export interface DiagramStyleChange {
	target: "node" | "edge";
	patch?: Partial<DiagramNodeStyle & DiagramEdgeStyle>;
	reset?: boolean;
	reverse?: boolean;
	shape?: string;
	size?: number;
	animated?: boolean;
	property?: { key: string; value: string };
}

export interface DiagramStylePanel {
	update: (selection: DiagramStyleSelection) => void;
	destroy: () => void;
}

export type DiagramArrow = "end" | "none" | "both";

/**
 * 公共绘制支持的形状，局部坐标原点为形状左上角
 */
export type DiagramShapeKind = "rect" | "round-rect" | "pill" | "ellipse" | "diamond" | "parallelogram" | "cylinder" | "wave-rect" | "framed-rect";

export interface DiagramPoint {
	x: number;
	y: number;
}

/**
 * 世界坐标中的矩形，x、y 为左上角
 */
export interface DiagramBox {
	x: number;
	y: number;
	width: number;
	height: number;
}

export interface DiagramViewport {
	x: number;
	y: number;
	zoom: number;
}

/**
 * 一个形状的绘制结果，fill 为干净的闭合轮廓，stroke 为描边，hachure 为排线
 */
export interface DiagramShapeDrawing {
	fill: string;
	stroke: string;
	hachure: string;
}

export interface DiagramShapeOptions {
	radius?: number;
	fillStyle?: DiagramFillStyle;
	hachureGap?: number;
}

/**
 * 连线的绘制结果，点位均为世界坐标
 */
export interface DiagramEdgeChange {
	style?: DiagramEdgeStyle;
	from?: string;
	to?: string;
	fromPort?: DiagramSide;
	toPort?: DiagramSide;
	controlPoints?: DiagramPoint[];
	waypoints?: DiagramPoint[];
	labelOffset?: number;
}

export interface DiagramEdgeDrawing {
	canReconnectFrom?: boolean;
	canReconnectTo?: boolean;
	routeInput?: DiagramEdgeRouteInput;
	decorate?: (drawing: DiagramEdgeDrawing) => DiagramEdgeDrawing;
	line: string;
	head: string;
	headFill: string;
	hit: string;
	points: DiagramPoint[];
	controlPoints?: DiagramPoint[];
	bezierControls?: DiagramPoint[];
	labelPoint: DiagramPoint;
}

/**
 * 连线两端的出入边与沿边偏移，由端口分配计算，同一侧的多条连线均匀错开
 */
export interface DiagramPortPlan {
	channelOffset?: number;
	channelSegments?: Array<{ index: number; offset: number }>;
	fromSide: DiagramSide;
	toSide: DiagramSide;
	fromOffset: number;
	toOffset: number;
}

export interface DiagramEdgeRouteInput {
	fromPort?: DiagramSide;
	toPort?: DiagramSide;
	controlPoints?: DiagramPoint[];
	isRadial?: boolean;
	fromBox: DiagramBox;
	toBox: DiagramBox;
	fromShape: DiagramShapeKind;
	toShape: DiagramShapeKind;
	obstacles: DiagramBox[];
	direction: DiagramDirection;
	look: DiagramLook;
	seed: number;
	arrow?: DiagramArrow;
	parallelIndex: number;
	parallelCount: number;
	isSelfLoop?: boolean;
	labelPosition?: "middle" | "start";
	ports?: DiagramPortPlan | null;
	waypoints?: DiagramPoint[] | null;
	manualWaypoints?: DiagramPoint[];
	labelOffset?: number;
	routing?: DiagramRouting;
	startArrow?: DiagramArrowKind;
	endArrow?: DiagramArrowKind;
	strokeWidth?: number;
}

/**
 * 待放置的连线标签：points 为连线走线，width、height 为标签底框尺寸
 */
export interface DiagramLabelInput {
	id: string;
	points: DiagramPoint[];
	width: number;
	height: number;
	isNearStart?: boolean;
}

export interface DiagramLayeredNode {
	id: string;
	width: number;
	height: number;
	position?: DiagramPoint | null;
}

export interface DiagramLayeredEdge {
	from: string;
	to: string;
}

export interface DiagramLayeredOptions {
	direction: DiagramDirection;
	rankGap: number;
	nodeGap: number;
}

/**
 * 分层布局结果：positions 为左上角坐标，reversedEdges 为去环时反转的连线序号，waypoints 为跨层连线沿虚拟节点的建议拐点（按连线序号，方向与连线一致）
 */
export interface DiagramLayeredResult {
	positions: Record<string, DiagramPoint>;
	ranks: Record<string, number>;
	reversedEdges: number[];
	waypoints: Record<number, DiagramPoint[]>;
}

export interface DiagramTreeNode {
	id: string;
	parentId: string | null;
	width: number;
	height: number;
	position?: DiagramPoint | null;
}

export interface DiagramTreeOptions {
	direction: DiagramTreeDirection;
	levelGap: number;
	siblingGap: number;
	isBalanced?: boolean;
}

/**
 * 树布局结果：sides 记录节点展开方向，思维导图据此决定连线从哪一侧出发
 */
export interface DiagramTreeResult {
	positions: Record<string, DiagramPoint>;
	depths: Record<string, number>;
	sides: Record<string, DiagramTreeDirection>;
}

export interface DiagramTextBlock {
	lines: string[];
	width: number;
	height: number;
}

export interface DiagramTextOptions {
	maxWidth: number;
	formalSize: number;
	sketchSize: number;
	lineHeight: number;
}

export interface DiagramHistory<TSnapshot> {
	push: (snapshot: TSnapshot, mergeKey?: string | null) => void;
	undo: (current: TSnapshot) => TSnapshot | null;
	redo: (current: TSnapshot) => TSnapshot | null;
	canUndo: () => boolean;
	canRedo: () => boolean;
	clear: () => void;
}

/**
 * 交互控制器回调，坐标均为世界坐标
 */
export interface DiagramConnectionDraft {
	position: DiagramPoint;
	index: number;
	value?: string;
	property?: string;
	label: string;
}

export interface DiagramControllerCallbacks {
	getLeftInset?: () => number;
	isEditable: () => boolean;
	getNodeBoxes: () => Record<string, DiagramBox>;
	getSelection: () => string[];
	getAnchorPoint?: (id: string) => DiagramPoint | null;
	onSelect: (ids: string[]) => void;
	onPreviewMove?: (offsets: Record<string, DiagramPoint>) => void;
	onMove?: (positions: Record<string, DiagramPoint>, mergeKey: string | null) => void;
	getEdgeNodeBoxes?: (edgeId?: string, endpoint?: string) => Record<string, DiagramBox>;
	getEdgeDrawing?: (id: string) => DiagramEdgeDrawing | null;
	onEdgeChange?: (id: string, change: DiagramEdgeChange) => void;
	onConnect?: (fromId: string, toId: string, ports?: DiagramEdgeChange, draft?: DiagramConnectionDraft) => void;
	mountConnectionMenu?: (point: DiagramPoint, buttons: HTMLButtonElement[], onSelect: (index: number) => void) => (() => void);
	onDelete?: (ids: string[]) => void;
	onUndo?: () => void;
	onRedo?: () => void;
	onEditText?: (id: string) => void;
	onViewportChange?: (viewport: DiagramViewport) => void;
	getAllIds?: () => string[];
	onDuplicate?: (ids: string[]) => void;
	onCopy?: (ids: string[]) => void;
	onPaste?: () => void;
}

export interface DiagramController {
	getViewport: () => DiagramViewport;
	setViewport: (viewport: DiagramViewport) => void;
	applyViewport: () => void;
	zoomBy: (factor: number) => void;
	fit: () => void;
	getWorldCenter: () => DiagramPoint;
	getScreenBox: (box: DiagramBox) => DiagramBox;
	isBusy: () => boolean;
	destroy: () => void;
}

export interface DiagramTextEditorOptions {
	box: DiagramBox;
	value: string;
	fontSize: number;
	isSketch: boolean;
	onCommit: (value: string) => void;
	onCancel?: () => void;
}

/**
 * 演示页图示卡片的公共参数，由图示分区头部的外观与编辑切换传入
 */
export interface DiagramDemoCardProps {
	look: DiagramLook;
	editable: boolean;
}
