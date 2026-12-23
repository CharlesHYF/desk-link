/**
 * 处理设计画布的指针放置与自动滚动
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import {
	getPlacement,
	getScrollOffset,
	isDragDistance,
	cloneSchema,
	moveNode,
	formMaterialRegistry,
} from "@/utils/lowcode";

import type { DesignerState } from "@/utils/lowcode";
import type { SharedEditor } from "./view";
import type { LowcodeNode, LowcodeMaterial } from "@/types";
export type PointerEditor = SharedEditor &
	Pick<DesignerState, "optionDragIndex"> & {
		addField(type: string, index?: number, parentId?: string): void;
		tree?: {
			nodes(): LowcodeNode[];
			move(id: string, index: number, parentId?: string): void;
			canPlace(type?: string, id?: string, parentId?: string): boolean;
			getMaterial(type: string): LowcodeMaterial | undefined;
		};
	};
const GHOST_POINTER_OFFSET = 12;
export function attachDesignerPointer(root: HTMLElement, editor: PointerEditor): () => void {
	const formEditor = editor.tree ? undefined : (editor as DesignerState);
	const canvas = root.querySelector<HTMLElement>(".ch-lc__canvas")!;
	const workspace = root.querySelector<HTMLElement>(".ch-lc__workspace")!;
	const ghost = root.querySelector<HTMLElement>(".ch-lc__ghost")!;
	const line = root.querySelector<HTMLElement>(".ch-lc__drop-line")!;
	let drag: {
		type?: string;
		id?: string;
		x: number;
		y: number;
		active: boolean;
		index: number;
		valid: boolean;
		parentId?: string;
		isExternal?: boolean;
	} | null = null;
	let isDestroyed = false;
	let scrollFrame = 0;
	let scrollOffset = 0;
	const cleanups: Array<() => void> = [];
	function listen<K extends keyof HTMLElementEventMap>(
		name: K,
		listener: (event: HTMLElementEventMap[K]) => void,
		options?: AddEventListenerOptions,
	): void {
		root.addEventListener(name, listener, options);
		cleanups.push(() => {
			root.removeEventListener(name, listener, options);
		});
	}
	function startDrag(event: PointerEvent, type?: string, id?: string, isExternal = false): void {
		if (editor.isPreview) {
			return;
		}
		drag = {
			type,
			id,
			x: event.clientX,
			y: event.clientY,
			active: false,
			index: 0,
			valid: false,
			isExternal,
		};
	}
	function cancelDrag(): void {
		drag = null;
		ghost.hidden = true;
		for (const highlighted of root.querySelectorAll(".is-drop-target")) {
			highlighted.classList.remove("is-drop-target");
		}
		line.hidden = true;
		editor.optionDragIndex = -1;
		scrollOffset = 0;
		cancelAnimationFrame(scrollFrame);
	}
	function scrollCanvas(): void {
		if (!drag?.active || isDestroyed) {
			return;
		}
		workspace.scrollTop += scrollOffset;
		scrollFrame = requestAnimationFrame(scrollCanvas);
	}

	function moveDrag(event: PointerEvent): void {
		if (!drag) {
			return;
		}
		if (!drag.active && !isDragDistance(drag.x, drag.y, event.clientX, event.clientY)) {
			return;
		}
		event.preventDefault();
		if (!drag.active) {
			drag.active = true;
			scrollFrame = requestAnimationFrame(scrollCanvas);
		}
		ghost.hidden = false;
		ghost.textContent = drag.type
			? (editor.tree || formMaterialRegistry).getMaterial(drag.type)?.name || drag.type
			: "移动字段";
		const rootRect = root.getBoundingClientRect();
		ghost.style.left = `${event.clientX - rootRect.left + GHOST_POINTER_OFFSET}px`;
		ghost.style.top = `${event.clientY - rootRect.top + GHOST_POINTER_OFFSET}px`;
		let rectangle = canvas.getBoundingClientRect();
		drag.valid =
			event.clientX >= rectangle.left &&
			event.clientX <= rectangle.right &&
			event.clientY >= rectangle.top &&
			event.clientY <= Math.min(rectangle.bottom, rootRect.bottom);
		let destination = canvas;
		if (editor.tree && drag.valid) {
			const target = document.elementFromPoint(event.clientX, event.clientY) as HTMLElement | null;
			const candidate = target?.closest<HTMLElement>("[data-drop-id]");
			if (candidate && canvas.contains(candidate)) {
				destination = candidate;
			}
			drag.parentId = destination.dataset.dropId;
			drag.valid = editor.tree.canPlace(drag.type, drag.id, drag.parentId);
		}
		for (const highlighted of root.querySelectorAll(".is-drop-target")) {
			highlighted.classList.remove("is-drop-target");
		}
		if (drag.valid && destination !== canvas) {
			destination.classList.add("is-drop-target");
		}
		const rectangles: DOMRect[] = [];
		for (const entry of destination.querySelectorAll<HTMLElement>("[data-node-id]")) {
			if (
				editor.tree &&
				entry.parentElement?.closest("[data-drop-id]") !==
					(destination === canvas ? null : destination)
			) {
				continue;
			}
			if (entry.dataset.nodeId !== drag.id) {
				rectangles.push(entry.getBoundingClientRect());
			}
		}
		drag.index = getPlacement(rectangles, event.clientY);
		rectangle = destination.getBoundingClientRect();
		line.hidden = !drag.valid;
		line.style.left = `${rectangle.left - rootRect.left}px`;
		line.style.width = `${rectangle.width}px`;
		const position =
			rectangles[drag.index]?.top ?? rectangles[rectangles.length - 1]?.bottom ?? rectangle.top;
		line.style.top = `${position - rootRect.top}px`;
		const viewport = workspace.getBoundingClientRect();
		scrollOffset = getScrollOffset(viewport.top, viewport.bottom, event.clientY);
	}
	listen("pointermove", moveDrag);
	function endDrag(event: PointerEvent): void {
		const optionTarget = (event.target as HTMLElement).closest<HTMLElement>("[data-option-index]");
		if (
			optionTarget &&
			editor.optionDragIndex >= 0 &&
			formEditor?.schema &&
			formEditor?.updateField
		) {
			const destination = Number(optionTarget.dataset.optionIndex);
			const field = formEditor?.schema.fields.find((entry) => entry.id === editor.selectedId);
			if (field && destination !== editor.optionDragIndex) {
				const options = cloneSchema(field.props.options) as Array<{ label: string; value: string }>;
				const [moved] = options.splice(editor.optionDragIndex, 1);
				options.splice(destination, 0, moved);
				editor.optionDragIndex = -1;
				formEditor?.updateField({
					props: {
						...field.props,
						options,
					},
				});
			}
		}
		const current = drag;
		if (current?.isExternal && !current.active && current.type) {
			editor.addField(current.type);
		}
		if (current?.active && current.valid) {
			if (current.type) {
				editor.addField(current.type, current.index, current.parentId);
			}
			if (current.id && editor.tree) {
				editor.tree.move(current.id, current.index, current.parentId);
			} else if (current.id && formEditor?.schema && formEditor?.updateSchema) {
				formEditor?.updateSchema(
					{
						...formEditor?.schema,
						fields: moveNode(formEditor?.schema.fields, current.id, current.index),
					},
					true,
				);
			}
		}
		if (current?.active || current?.isExternal) {
			const suppressClick = (event: MouseEvent): void => {
				event.stopPropagation();
				event.preventDefault();
			};
			listen("click", suppressClick, {
				capture: true,
				once: true,
			});
			setTimeout(() => {
				root.removeEventListener("click", suppressClick, true);
			}, 0);
		}
		cancelDrag();
	}
	listen("pointerup", endDrag);
	listen("pointerleave", cancelDrag);
	listen("pointercancel", cancelDrag);
	listen("keydown", (event) => {
		if ((event.target as HTMLElement).closest("input, textarea, select, [contenteditable]")) {
			return;
		}
		const modifier = event.ctrlKey || event.metaKey;
		if (modifier && event.key.toLowerCase() === "z") {
			event.preventDefault();
			event.shiftKey ? editor.redo() : editor.undo();
		}
		if (modifier && event.key.toLowerCase() === "d") {
			event.preventDefault();
			editor.operateField("复制");
		}
		if (event.key === "Delete") {
			event.preventDefault();
			editor.operateField("删除");
		}
		if (event.altKey && ["ArrowUp", "ArrowDown"].includes(event.key)) {
			event.preventDefault();
			editor.operateField(event.key === "ArrowUp" ? "上移" : "下移");
		}
	});

	listen("pointerdown", (event) => {
		const pointer = event as PointerEvent;
		const target = pointer.target as HTMLElement;
		if (pointer.button !== 0 || target.closest(".ch-lc__selection-tools")) {
			return;
		}
		const option = target.closest<HTMLElement>("[data-option-index]");
		if (option && target.closest('button[aria-label^="拖动选项"]')) {
			editor.optionDragIndex = Number(option.dataset.optionIndex);
		}
		const material = target.closest<HTMLElement>("[data-material]");
		const node = target.closest<HTMLElement>("[data-node-id]");
		if (material) {
			startDrag(pointer, material.dataset.material);
		} else if (node) {
			startDrag(pointer, undefined, node.dataset.nodeId);
		}
	});
	function startExternalDrag(event: PointerEvent): void {
		const material = (event.target as HTMLElement).closest<HTMLElement>("[data-material]");
		if (!material || root.contains(material) || event.button !== 0) {
			return;
		}
		if (
			material.closest<HTMLElement>("[data-lowcode-owner]")?.dataset.lowcodeOwner !== editor.ownerId
		) {
			return;
		}
		startDrag(event, material.dataset.material, undefined, true);
		editor.isMaterialsOpen = false;
		editor.refresh();
	}
	function endExternalDrag(event: PointerEvent): void {
		if (drag?.isExternal) {
			endDrag(event);
		}
	}
	function moveExternalDrag(event: PointerEvent): void {
		if (drag?.isExternal && !root.contains(event.target as Node)) {
			moveDrag(event);
		}
	}
	document.addEventListener("pointermove", moveExternalDrag);
	document.addEventListener("pointerdown", startExternalDrag, true);
	document.addEventListener("pointerup", endExternalDrag);
	cleanups.push(() => {
		document.removeEventListener("pointerdown", startExternalDrag, true);
		document.removeEventListener("pointerup", endExternalDrag);
		document.removeEventListener("pointermove", moveExternalDrag);
	});

	return () => {
		isDestroyed = true;
		cancelDrag();
		for (const cleanup of cleanups) {
			cleanup();
		}
	};
}
