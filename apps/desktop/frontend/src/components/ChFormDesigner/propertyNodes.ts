/**
 * 定义属性面板的控件描述与事件
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
export interface PropertyNode {
	tag: string;
	className: string;
	textContent: string;
	value: string;
	type: string;
	choices: string[][];
	dataset: Record<string, string>;
	children: PropertyNode[];
	events: Record<string, (event: Event) => void>;
	onclick?: () => void;
	onChange?: (value: string) => void;
	append(...children: PropertyNode[]): void;
	addEventListener(name: string, listener: (event: Event) => void): void;
}
export function createElement(tag: string, className = "", textContent = ""): PropertyNode {
	return {
		tag,
		className,
		textContent,
		value: "",
		type: "text",
		choices: [],
		dataset: {},
		children: [],
		events: {},
		append(...children) {
			this.children.push(...children);
		},
		addEventListener(name, listener) {
			this.events[name] = listener;
		},
	};
}
export function createTool(label: string, action: () => void): PropertyNode {
	const node = createElement("tool", "", label);
	node.onclick = action;

	return node;
}
export function createProperty(
	host: PropertyNode,
	label: string,
	value: string,
	onChange: (value: string) => void,
	type = "text",
): PropertyNode {
	const node = createElement("property", "ch-lc__property", label);
	node.value = value;
	node.type = type;
	node.onChange = onChange;
	host.append(node);

	return node;
}
export function createChoice(
	host: PropertyNode,
	label: string,
	value: string,
	choices: string[][],
	onChange: (value: string) => void,
): PropertyNode {
	const node = createProperty(host, label, value, onChange);
	node.tag = "choice";
	node.choices = choices;

	return node;
}
