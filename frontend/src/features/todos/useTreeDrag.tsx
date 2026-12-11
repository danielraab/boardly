import {
	type Announcements,
	type DragEndEvent,
	type DragMoveEvent,
	PointerSensor,
	pointerWithin,
	TouchSensor,
	useSensor,
	useSensors,
} from "@dnd-kit/core";
import { type KeyboardEvent, useRef, useState } from "react";
import {
	type DragRow,
	isCurrent,
	pointerSlot,
	type Slot,
	slotsFor,
	type Target,
	targetOf,
	withoutSubtree,
} from "./tree";

/** The droppable ID of the end of a group. */
export const endId = (group: string) => `end:${group}`;

/** Where the drop line goes: below the row afterId, at depth. */
export type DropLine = { afterId: string; depth: number; blocked: boolean };

type KeyboardDrag = { id: string; slots: Slot[]; index: number };

function startPoint(event: Event): { x: number; y: number } | null {
	if ("clientY" in event && typeof event.clientY === "number") {
		return { x: (event as MouseEvent).clientX, y: event.clientY };
	}
	if ("touches" in event) {
		const touch = (event as TouchEvent).touches[0];
		return touch ? { x: touch.clientX, y: touch.clientY } : null;
	}
	return null;
}

/**
 * Dragging items of a tree to another place and depth, by pointer (sideways
 * by indent pixels per level) and by keyboard on the item's handle (Space
 * picks up and drops, the arrow keys move up, down, in and out, Escape
 * cancels). levels is the nesting limit and heightOf the levels of an
 * item's subtree; places that would be too deep are shown as blocked and
 * not dropped on. onDrop gets the target unless it is where the item is.
 */
export function useTreeDrag({
	rows,
	levels,
	heightOf,
	indent,
	onDrop,
	text,
}: {
	rows: DragRow[];
	levels: number;
	heightOf: (id: string) => number;
	indent: number;
	onDrop: (id: string, target: Target) => void;
	/** The texts announced to screen readers. */
	text: {
		name: (id: string) => string;
		pickedUp: (name: string) => string;
		place: (line: DropLine, rest: DragRow[], slot: Slot) => string;
		blocked: string;
		dropped: (name: string) => string;
		cancelled: (name: string) => string;
	};
}) {
	const [activeId, setActiveId] = useState<string | null>(null);
	const [pointer, setPointer] = useState<Slot | null>(null);
	const [keyboard, setKeyboard] = useState<KeyboardDrag | null>(null);
	const [announcement, setAnnouncement] = useState("");
	const rowsRef = useRef(rows);
	rowsRef.current = rows;

	const sensors = useSensors(
		useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
		useSensor(TouchSensor, {
			activationConstraint: { delay: 200, tolerance: 6 },
		}),
	);

	const draggedId = activeId ?? keyboard?.id ?? null;
	const cut = draggedId ? withoutSubtree(rows, draggedId) : null;
	const slot = activeId
		? pointer
		: keyboard
			? (keyboard.slots[keyboard.index] ?? null)
			: null;
	const line: DropLine | null =
		cut && slot
			? {
					afterId: cut.rest[slot.index - 1]?.id ?? "",
					depth: slot.depth,
					blocked: slot.blocked,
				}
			: null;

	function drop(id: string, s: Slot | null) {
		const c = withoutSubtree(rowsRef.current, id);
		if (!c || !s || s.blocked) return;
		const target = targetOf(c.rest, s, c.dragged);
		if (!isCurrent(target, c.dragged)) onDrop(id, target);
	}

	function slotFor(event: DragMoveEvent | DragEndEvent): Slot | null {
		const { active, over, delta, activatorEvent } = event;
		const c = withoutSubtree(rowsRef.current, String(active.id));
		const start = startPoint(activatorEvent);
		if (!c || !over || !start) return null;
		const overId = String(over.id);
		const { top, height } = over.rect;
		const offset = Math.round(delta.x / indent);
		const target = overId.startsWith("end:")
			? { endOf: overId.slice(4) }
			: {
					id: overId,
					fraction: height > 0 ? (start.y + delta.y - top) / height : 0.5,
				};
		return pointerSlot(
			c.rest,
			c.dragged,
			target,
			offset,
			levels,
			heightOf(c.dragged.id),
		);
	}

	function onHandleKeyDown(event: KeyboardEvent, id: string) {
		const name = text.name(id);
		if (keyboard?.id !== id) {
			if (event.key !== " " && event.key !== "Enter") return;
			event.preventDefault();
			event.stopPropagation();
			const c = withoutSubtree(rows, id);
			if (!c) return;
			const slots = slotsFor(c.rest, levels, heightOf(id));
			const index = Math.max(
				0,
				slots.findIndex(
					(s) => s.index === c.index && s.depth === c.dragged.depth,
				),
			);
			setKeyboard({ id, slots, index });
			setAnnouncement(text.pickedUp(name));
			return;
		}
		const current = keyboard.slots[keyboard.index];
		const move = (index: number) => {
			const next = keyboard.slots[index];
			if (!next) return;
			setKeyboard({ ...keyboard, index });
			const c = withoutSubtree(rows, id);
			if (c) {
				setAnnouncement(
					next.blocked
						? text.blocked
						: text.place(
								{
									afterId: c.rest[next.index - 1]?.id ?? "",
									depth: next.depth,
									blocked: next.blocked,
								},
								c.rest,
								next,
							),
				);
			}
		};
		switch (event.key) {
			case "ArrowUp":
			case "ArrowDown": {
				event.preventDefault();
				event.stopPropagation();
				const up = event.key === "ArrowUp";
				// The nearest slot at another index, closest to the current depth.
				const others = keyboard.slots
					.map((s, i) => ({ s, i }))
					.filter(({ s }) =>
						up ? s.index < current.index : s.index > current.index,
					);
				if (others.length === 0) return;
				const nextIndex = up
					? others[others.length - 1].s.index
					: others[0].s.index;
				const candidates = others.filter(({ s }) => s.index === nextIndex);
				const best = candidates.reduce((a, b) =>
					Math.abs(b.s.depth - current.depth) <
					Math.abs(a.s.depth - current.depth)
						? b
						: a,
				);
				move(best.i);
				break;
			}
			case "ArrowLeft":
			case "ArrowRight": {
				event.preventDefault();
				event.stopPropagation();
				const step = event.key === "ArrowRight" ? 1 : -1;
				const i = keyboard.slots.findIndex(
					(s) => s.index === current.index && s.depth === current.depth + step,
				);
				if (i >= 0) move(i);
				break;
			}
			case " ":
			case "Enter":
				event.preventDefault();
				event.stopPropagation();
				setKeyboard(null);
				if (current.blocked) {
					setAnnouncement(text.blocked);
					return;
				}
				drop(id, current);
				setAnnouncement(text.dropped(name));
				break;
			case "Escape":
				event.preventDefault();
				event.stopPropagation();
				setKeyboard(null);
				setAnnouncement(text.cancelled(name));
				break;
		}
	}

	const announcements: Announcements = {
		onDragStart: ({ active }) => text.pickedUp(text.name(String(active.id))),
		onDragOver: () => undefined,
		onDragEnd: ({ active }) => text.dropped(text.name(String(active.id))),
		onDragCancel: ({ active }) => text.cancelled(text.name(String(active.id))),
	};

	const reset = () => {
		setActiveId(null);
		setPointer(null);
	};

	return {
		draggedId,
		subtree: new Set(cut ? [cut.dragged.id, ...cut.subtree] : []),
		line,
		picked: keyboard?.id ?? null,
		activeId,
		announcement,
		onHandleKeyDown,
		onHandleBlur: (id: string) => {
			if (keyboard?.id === id) setKeyboard(null);
		},
		context: {
			sensors,
			collisionDetection: pointerWithin,
			accessibility: { announcements },
			onDragStart: ({ active }: { active: { id: string | number } }) => {
				setKeyboard(null);
				setActiveId(String(active.id));
			},
			onDragMove: (event: DragMoveEvent) => {
				const next = slotFor(event);
				setPointer((prev) =>
					prev?.index === next?.index &&
					prev?.depth === next?.depth &&
					prev?.blocked === next?.blocked
						? prev
						: next,
				);
			},
			onDragEnd: (event: DragEndEvent) => {
				drop(String(event.active.id), slotFor(event));
				reset();
			},
			onDragCancel: reset,
		},
	};
}
