import { errorMessage } from "../api";
import { loadJson, saveJson } from "../state/storage";
import { toast } from "../state/app.svelte";
import {
	MapService,
	type DataInfo,
	type EditorSettings,
	type ImportOptions,
	type MapChange,
	type MapInfo,
	type MatchPlan,
	type Palette,
	type Position,
	type RecentMap,
	type TileInfo,
} from "./data/api";
import { ItemIndex } from "./data/items";
import type { ViewOptions } from "./render/scene";
import { GROUND_FLOOR } from "./constants";

export type EditorMode = "objects" | "map";
export type Tool = "select" | "brush";
export type SelectionMode = "current" | "lower" | "visible";

export interface SelectionOptions {
	mode: SelectionMode;
	compensate: boolean;
}

export interface BrushSel {
	kind: string;
	name?: string;
	item?: number;
	house?: number;
	waypoint?: string;
	creature?: string;
	npc?: boolean;
	flag?: number;
	zone?: number;
	doorType?: string;
	look?: number;
	label: string;
}

export type MapDialog =
	| "data"
	| "import"
	| "minimap"
	| "brush"
	| "tools"
	| "shortcuts"
	| "warnings"
	| "text"
	| "collab"
	| "huntforge"
	| "room"
	| "learnBorder"
	| "quickReplace"
	| "matchItems"
	| null;

export type Focus =
	| { kind: "tile" }
	| { kind: "map" }
	| { kind: "town"; id: number }
	| { kind: "house"; id: number }
	| { kind: "waypoint"; name: string }
	| { kind: "zone"; id: number };

export type SidePanel = "library" | "world";

export interface FindResultRow {
	pos: Position;
	label: string;
	detail: string;
}

export interface Camera {
	x: number;
	y: number;
	zoom: number;
	floor: number;
}

const DEFAULT_CAMERA: Readonly<Camera> = { x: 0, y: 0, zoom: 1, floor: GROUND_FLOOR };

const VIEW_KEY = "map:view";
const BRUSH_KEY = "map:brush";
const FAVORITES_KEY = "map:favorites";
const SELECTION_KEY = "map:selection";

export const DEFAULT_SELECTION: Readonly<SelectionOptions> = {
	mode: "current",
	compensate: true,
};

export function parseSelectionOptions(raw: unknown): SelectionOptions {
	const obj = raw && typeof raw === "object" ? (raw as Partial<SelectionOptions>) : {};
	const mode: SelectionMode =
		obj.mode === "current" || obj.mode === "lower" || obj.mode === "visible" ? obj.mode : DEFAULT_SELECTION.mode;
	const compensate = typeof obj.compensate === "boolean" ? obj.compensate : DEFAULT_SELECTION.compensate;
	return { mode, compensate };
}

function loadSelection(): SelectionOptions {
	return parseSelectionOptions(loadJson<unknown>(SELECTION_KEY, DEFAULT_SELECTION));
}

const DEFAULT_VIEW: ViewOptions = {
	grid: false,
	lowerFloors: true,
	ghostHigher: false,
	shade: true,
	creatures: true,
	labels: true,
	spawns: true,
	houses: true,
	special: true,
	zones: false,
	pathing: false,
	animation: true,
	onlyModified: false,
	highlightItems: false,
	wallHooks: false,
	markers: true,
	tooltips: false,
	coords: false,
	ghostItems: false,
	markedItems: true,
	clientBox: false,
	lights: false,
	ambientLight: 15,
};

function loadFavorites(): BrushSel[] {
	const raw = loadJson<unknown[]>(FAVORITES_KEY, []);
	return raw.filter(
		(entry): entry is BrushSel =>
			!!entry &&
			typeof entry === "object" &&
			typeof (entry as BrushSel).kind === "string" &&
			typeof (entry as BrushSel).label === "string",
	);
}

class MapState {
	/** Not remembered: each start shows the start screen, which picks the editor. */
	mode = $state<EditorMode>("objects");
	data = $state<DataInfo | null>(null);
	maps = $state.raw<MapInfo[]>([]);
	recent = $state<RecentMap[]>([]);
	activeId = $state<number | null>(null);
	settings = $state<EditorSettings | null>(null);
	/** Keyboard shortcuts changed by the user: action id -> key combinations. */
	keys = $state.raw<Record<string, string[]>>({});
	loadWarnings = $state.raw<Record<number, string[]>>({});
	items = $state.raw<ItemIndex | null>(null);
	palette = $state.raw<Palette | null>(null);
	dataRev = $state(0);

	/** Selection until a brush is picked: a click must not draw by surprise. */
	tool = $state<Tool>("select");
	brush = $state<BrushSel | null>(null);
	size = $state(0);
	shape = $state<"square" | "circle">("square");
	variation = $state(0);
	/** Doodad density override (0: the brush's own). */
	thickness = $state(0);
	spawnTime = $state(0);
	direction = $state(2);
	fill = $state(false);
	reroll = $state(0);
	recentBrushes = $state<BrushSel[]>([]);
	favorites = $state<BrushSel[]>(loadFavorites());
	/** Item the library should show and scroll to (set by picking a brush from the map). */
	revealItem = $state<{ id: number } | null>(null);
	/** A brush picked from the map: the library shows its tab. */
	revealBrush = $state<{ name: string; kind: string } | null>(null);
	/** A palette tab asked for from a menu or a shortcut; the library shows it and clears this. */
	paletteTab = $state<"terrain" | "decor" | "items" | "creatures" | null>(null);
	/** Where the camera was before each jump, per map (Navigate › Previous position). */
	posHistory = $state.raw<Record<number, Position[]>>({});

	view = $state<ViewOptions>(loadJson(VIEW_KEY, DEFAULT_VIEW));
	selection = $state<SelectionOptions>(loadSelection());
	clipboardRev = $state(0);
	cams = $state<Record<number, Camera>>({});
	hover = $state.raw<Position | null>(null);
	/** Tile the suggestion popup suggests items for; null closed. */
	suggest = $state.raw<Position | null>(null);
	inspect = $state.raw<Position | null>(null);
	tile = $state.raw<TileInfo | null>(null);
	/** Inspector content; null shows the map. */
	focus = $state<Focus | null>(null);
	side = $state<SidePanel>("library");
	findOpen = $state(false);
	findPreset = $state<{ ids?: number[]; kind?: string; inSelection?: boolean; replace?: boolean } | null>(null);
	/** The list of the find panel; agent: an AI agent listed it (show_results), not a search. */
	results = $state.raw<{ title: string; items: FindResultRow[]; more: boolean; agent?: boolean } | null>(null);
	/** Command palette: null closed, otherwise the text it opens with. */
	command = $state<string | null>(null);
	dialog = $state<MapDialog>(null);
	/** The items of another server the match dialog shows, to paste them or (with options) to import a map. */
	match = $state.raw<{ plan: MatchPlan; mapId: number; importOptions?: ImportOptions } | null>(null);
	/** Tile right-clicked when opening Hunt Forge from the map context menu. */
	huntForgeAnchor = $state.raw<Position | null>(null);
	/** Item ID to pre-select when opening Quick Replace Items from a tile right-click. */
	quickReplaceAnchorItem = $state<number>(0);
	/** Initial tab mode when opening Learn Border dialog ("selection" or "map"). */
	learnBorderMode = $state<"selection" | "map">("selection");
	/** Item shown in the text dialog (index among the tile items, ground excluded). */
	textItem = $state<{ pos: Position; index: number } | null>(null);
	editBrush = $state<{ name: string; type: string } | null>(null);
	pasting = $state(false);
	/** The play view shows the map in place of the editor, the player starting here (null: editing). */
	play = $state<Position | null>(null);
	/** Where the player of the play view stands now (null: not playing here). */
	player = $state<Position | null>(null);
	/** A click on the map picks a position for this callback (teleport destinations). */
	pick = $state<{ label: string; done: (position: Position) => void } | null>(null);
	busy = $state<string | null>(null);
	loading = $state<{ name: string; step: string; percent: number; title?: string; cancel?: () => void } | null>(null);

	readonly active = $derived<MapInfo | null>(this.maps.find((open) => open.id === this.activeId) ?? null);

	// Empty drags can still be cleared even when the area generator hides the box.
	readonly canDeselect = $derived(!!(this.active?.selection || this.active?.selectionBox));

	readonly roomBox = $derived.by(() => {
		const box = this.active?.selectionBox;
		if (!box || box.from.z !== this.floor) return null;
		const width = box.to.x - box.from.x + 1;
		const height = box.to.y - box.from.y + 1;
		return width >= 5 && height >= 5 && width <= 128 && height <= 128 ? box : null;
	});

	get cam(): Camera {
		const id = this.activeId;
		return (id !== null && this.cams[id]) || DEFAULT_CAMERA;
	}

	get floor(): number {
		return this.cam.floor;
	}
}

export const map = new MapState();

$effect.root(() => {
	$effect(() => saveJson(VIEW_KEY, map.view));
	$effect(() => saveJson(SELECTION_KEY, $state.snapshot(map.selection)));
	$effect(() => saveJson(BRUSH_KEY, { size: map.size, shape: map.shape }));
	$effect(() => saveJson(FAVORITES_KEY, $state.snapshot(map.favorites)));
});

{
	const brush = loadJson(BRUSH_KEY, { size: 0, shape: "square" as "square" | "circle" });
	map.size = brush.size;
	map.shape = brush.shape;
}

type ChangeListener = (id: number, change: MapChange) => void;
const listeners = new Set<ChangeListener>();

export function onMapChange(listener: ChangeListener): () => void {
	listeners.add(listener);
	return () => listeners.delete(listener);
}

export function applyChange(id: number, change: MapChange | null | undefined): void {
	if (!change) return;
	const info = change.info;
	if (info) {
		const index = map.maps.findIndex((open) => open.id === id);
		if (index >= 0) {
			// Towns, houses and waypoints are only sent with meta changes.
			const old = map.maps[index];
			map.maps = map.maps.with(
				index,
				change.meta
					? info
					: {
							...info,
							towns: old.towns,
							houses: old.houses,
							waypoints: old.waypoints,
							zones: old.zones,
							bounds: old.bounds,
							hasBounds: old.hasBounds,
						},
			);
		}
	}
	for (const listener of listeners) listener(id, change);
	for (const warning of change.warnings ?? []) toast(warning, "info", 6000);
	if (map.inspect && id === map.activeId) void refreshTile();
}

export async function edit(call: (id: number) => Promise<MapChange>): Promise<MapChange | null> {
	const id = map.activeId;
	if (id === null) return null;
	try {
		const change = await call(id);
		applyChange(id, change);
		return change;
	} catch (err) {
		toast(errorMessage(err), "error");
		return null;
	}
}

export async function refreshTile(): Promise<void> {
	const id = map.activeId;
	const position = map.inspect;
	if (id === null || !position) {
		map.tile = null;
		return;
	}
	try {
		const tile = await MapService.Tile(id, position);
		if (map.inspect === position) map.tile = tile;
	} catch {
		map.tile = null;
	}
}

function setEditorPrefs(prefs: {
	settings: EditorSettings;
	keys: Record<string, string[] | null | undefined> | null;
}): void {
	map.settings = prefs.settings;
	map.keys = Object.fromEntries(Object.entries(prefs.keys ?? {}).map(([key, keys]) => [key, keys ?? []]));
}

/** Loads the map editor settings and keys when the map editor has not loaded them yet. */
export async function loadEditorPrefs(): Promise<void> {
	if (map.settings) return;
	try {
		setEditorPrefs(await MapService.EditorPrefs());
	} catch (err) {
		toast(errorMessage(err), "error");
	}
}

let dataRequest = 0;
let pendingForce = false;

export async function loadMapData(force = false, activate = true): Promise<void> {
	if (force) pendingForce = true;
	const request = ++dataRequest;
	try {
		const status = await MapService.Status();
		if (request !== dataRequest) return;
		map.recent = status.recent ?? [];
		setEditorPrefs(status);
		map.maps = status.maps ?? [];
		// Maps the backend no longer has (closed elsewhere) leave nothing behind.
		const openIds = new Set(map.maps.map((info) => info.id));
		for (const id of new Set([
			...Object.keys(map.cams),
			...Object.keys(map.loadWarnings),
			...Object.keys(map.posHistory),
		]).values())
			if (!openIds.has(Number(id))) forgetMap(Number(id));
		if (map.activeId === null || !map.maps.some((open) => open.id === map.activeId))
			map.activeId = map.maps[0]?.id ?? null;
		const id = map.activeId;
		if (!status.data?.ready) {
			map.data = status.data;
			map.items = null;
			map.palette = null;
			return;
		}
		const prevData = map.data;
		map.data = status.data;
		const statusChanged =
			!!prevData &&
			(prevData.client !== status.data.client ||
				prevData.mode !== status.data.mode ||
				prevData.otbPath !== status.data.otbPath);
		if (!pendingForce && !statusChanged && map.items && map.palette && id === null) {
			return;
		}
		const view = await MapService.ViewData(id ?? 0, activate);
		if (request !== dataRequest || id !== map.activeId) return;
		// Another client, item id mode or items.otb means other items.
		const modeChanged =
			statusChanged ||
			(!!prevData &&
				(prevData.client !== view.data.client ||
					prevData.mode !== view.data.mode ||
					prevData.otbPath !== view.data.otbPath));
		map.data = view.data;
		if (pendingForce || !map.items || !map.palette || modeChanged) {
			map.items = new ItemIndex(view.items);
			map.palette = view.palette;
			map.dataRev++;
			pendingForce = false;
		}
		if (modeChanged) {
			map.brush = null;
			map.tool = "select";
			map.recentBrushes = [];
			map.pasting = false;
			map.results = null;
		}
	} catch (err) {
		if (request === dataRequest) {
			const msg = errorMessage(err);
			map.data = { ...(map.data ?? ({} as DataInfo)), ready: false, error: msg };
			toast(msg, "error");
		}
	}
}

export async function reloadPalette(): Promise<void> {
	try {
		map.palette = await MapService.Palette();
		map.dataRev++;
	} catch (err) {
		toast(errorMessage(err), "error");
	}
}

/** Warnings in a load warning list: "N more not listed: …" lines count N. */
export function warningCount(list: string[] | undefined): number {
	let count = 0;
	for (const warning of list ?? []) count += Number(warning.match(/^(\d+) more not listed: /)?.[1] ?? 1);
	return count;
}

/** Drops a closed map and everything kept per map (camera, load warnings, position history). */
export function forgetMap(id: number): void {
	map.maps = map.maps.filter((open) => open.id !== id);
	const without = <T>(record: Record<number, T>): Record<number, T> => {
		if (!(id in record)) return record;
		const { [id]: _dropped, ...rest } = record;
		return rest;
	};
	map.loadWarnings = without(map.loadWarnings);
	map.posHistory = without(map.posHistory);
	if (id in map.cams) delete map.cams[id];
	if (map.activeId === id) {
		map.activeId = map.maps[0]?.id ?? null;
		map.inspect = null;
		map.tile = null;
		map.focus = null;
	}
}

export function setCam(id: number, change: Partial<Camera>): void {
	const current = map.cams[id] ?? DEFAULT_CAMERA;
	map.cams[id] = { ...current, ...change };
}

export function selectBrush(brush: BrushSel): void {
	map.brush = brush;
	map.tool = "brush";
	map.pasting = false;
	if (brush.kind !== "raw" || brush.item) {
		map.recentBrushes = [
			brush,
			...map.recentBrushes.filter((recent) => brushKey(recent) !== brushKey(brush)),
		].slice(0, 12);
	}
}

/** Selection of a brush from the brush data by name and kind (a
 * decoration brush paints as a wall). */
export function namedBrush(name: string, kind: string, look?: number): BrushSel {
	look ??= map.palette?.brushes?.find((brush) => brush?.name === name)?.look;
	return { kind: kind === "decoration" ? "wall" : kind, name, look, label: name };
}

export function useCreature(creature: { name: string; npc?: boolean }): void {
	selectBrush({ kind: "creature", creature: creature.name, npc: !!creature.npc, label: creature.name });
}

function brushKey(brush: BrushSel): string {
	return `${brush.kind}:${brush.name ?? ""}:${brush.item ?? ""}:${brush.house ?? ""}:${brush.creature ?? ""}:${brush.flag ?? ""}:${brush.zone ?? ""}:${brush.waypoint ?? ""}:${brush.doorType ?? ""}`;
}

export function isBrushActive(brush: BrushSel): boolean {
	return !!map.brush && map.tool === "brush" && brushKey(map.brush) === brushKey(brush);
}

export function isFavoriteBrush(brush: BrushSel): boolean {
	const list = Array.isArray(map.favorites) ? map.favorites : [];
	const key = brushKey(brush);
	return list.some((fav) => brushKey(fav) === key);
}

export function toggleFavoriteBrush(brush: BrushSel): boolean {
	const list = Array.isArray(map.favorites) ? map.favorites : [];
	const key = brushKey(brush);
	const exists = list.some((fav) => brushKey(fav) === key);
	if (exists) {
		map.favorites = list.filter((fav) => brushKey(fav) !== key);
		return false;
	}
	map.favorites = [brush, ...list].slice(0, 64);
	return true;
}

export function setSelectionMode(mode: SelectionMode): void {
	map.selection.mode = mode;
}

export function toggleCompensateSelection(): void {
	map.selection.compensate = !map.selection.compensate;
}

/** Resolves the floor-mode and compensation arguments passed to MapService.SelectRect.
 * Intentionally independent of map.view.lowerFloors (viewing is not selection). */
export function resolveSelectionArgs(selection: SelectionOptions = map.selection): {
	floors: SelectionMode;
	compensate: boolean;
} {
	return {
		floors: selection.mode,
		compensate: selection.compensate,
	};
}

export function creatureOutfit(name: string | undefined): number {
	if (!name) return 0;
	return map.palette?.creatures?.find((creature) => creature?.name === name)?.outfit.lookType ?? 0;
}
