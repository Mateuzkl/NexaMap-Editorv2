// Workspace layout of the map editor: which side panels are shown, and the
// "previous position" history of the camera (RME: Navigate › Go to previous
// position). Panel visibility is remembered between sessions.
import { readJson, saveJson } from "../../state/storage";
import type { Position } from "../data/api";

export interface PanelLayout {
	/** Left side: the brush palette (Library) and the World panel. */
	palette: boolean;
	/** Right side: minimap, find results and the inspector. */
	inspector: boolean;
	/** The minimap window on the right side. */
	minimap: boolean;
}

const PANELS_KEY = "map:panels";

export function loadPanels(stored: unknown = readJson(PANELS_KEY)): PanelLayout {
	const value = (stored && typeof stored === "object" ? stored : {}) as Partial<Record<keyof PanelLayout, unknown>>;
	return {
		palette: value.palette !== false,
		inspector: value.inspector !== false,
		minimap: value.minimap !== false,
	};
}

export const panels = $state<PanelLayout>(loadPanels());

$effect.root(() => {
	$effect(() => saveJson(PANELS_KEY, $state.snapshot(panels)));
});

/** Hides both side panels for the widest map area; shows them again when any is hidden. */
export function toggleMapFocus(): void {
	const show = !panels.palette && !panels.inspector;
	panels.palette = show;
	panels.inspector = show;
}

/** The minimap lives in the inspector panel: showing it shows the panel too. */
export function toggleMinimap(): void {
	const show = !(panels.minimap && panels.inspector);
	panels.minimap = show;
	if (show) panels.inspector = true;
}

export const POSITION_HISTORY_MAX = 32;

/**
 * Remembers `from` before a jump, skipping a repeat of the last entry and
 * dropping the oldest past `max`. Returns a new list.
 */
export function pushPosition(history: Position[], from: Position, max = POSITION_HISTORY_MAX): Position[] {
	const last = history[history.length - 1];
	if (last && last.x === from.x && last.y === from.y && last.z === from.z) return history;
	const next = [...history, { x: from.x, y: from.y, z: from.z }];
	return next.length > max ? next.slice(next.length - max) : next;
}
