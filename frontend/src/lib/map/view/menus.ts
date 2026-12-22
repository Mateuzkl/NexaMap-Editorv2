import { app, openSettings, toast } from "../../state/app.svelte";
import { ask } from "../../confirm.svelte";
import type { MenuEntry } from "../../menu.svelte";
import { MapService, fmtPos, type Position, type TileInfo, type TileItem } from "../data/api";
import { ItemFlags, TileFlags, type TileData } from "../data/chunks";
import { goTo, mapCommands, selectionScope } from "./commands";
import {
	edit,
	isFavoriteBrush,
	map,
	namedBrush,
	selectBrush,
	setSelectionMode,
	toggleCompensateSelection,
	toggleFavoriteBrush,
	useCreature,
	warningCount,
	type BrushSel,
} from "../state.svelte";
import { addHouse, addTown, addWaypoint } from "../editor/world";
import { keyLabel } from "./keys";
import { panels, toggleMapFocus, toggleMinimap } from "./layout.svelte";
import { MAX_FLOOR } from "../constants";
import type { ViewOptions } from "../render/scene";

const noMap = () => map.activeId === null;
const noSelection = () => !map.active?.selection;
const noClient = () => !app.open;

const generateArea: MenuEntry = {
	label: "Gerar área na seleção…",
	action: () => {
		if (map.roomBox) map.dialog = "room";
		else toast("Em Selection Mode → Current Floor, arraste um retângulo de 5 a 128 tiles por lado.", "info");
	},
	disabled: noMap,
};

/** A position as the Lua table server scripts use, like RME's Copy Position. */
export function luaPos(position: Position): string {
	return `{x = ${position.x}, y = ${position.y}, z = ${position.z}}`;
}

function copy(text: string) {
	navigator.clipboard.writeText(text).then(
		() => toast(`Copied ${text}`),
		() => toast("Clipboard is not available.", "error"),
	);
}

type ViewToggle = { [Key in keyof ViewOptions]: ViewOptions[Key] extends boolean ? Key : never }[keyof ViewOptions];
const toggle = (key: ViewToggle, label: string, keys?: string): MenuEntry => ({
	label,
	keys,
	checked: () => !!map.view[key],
	action: () => (map.view[key] = !map.view[key]),
});

/** Cleanup and border tools of the map (MapService.Tool names), like RME's Edit › Other Options. */
const runTool = (
	label: string,
	name: string,
	options: { inSelection?: boolean; needsSelection?: boolean; confirm?: string } = {},
): MenuEntry => ({
	label,
	action: async () => {
		if (
			options.confirm &&
			!(await ask({ title: label.replace(/…$/, ""), message: options.confirm, ok: "Continue" }))
		)
			return;
		await mapCommands.tool(name, !!options.inSelection, label.replace(/…$/, ""));
	},
	disabled: options.needsSelection ? noSelection : noMap,
});

/** Find presets (FindPanel kinds), like RME's Search menu. */
const FIND_KINDS: { kind: string; label: string; mapOnly?: boolean }[] = [
	{ kind: "unique", label: "Find unique ids" },
	{ kind: "action", label: "Find action ids" },
	{ kind: "container", label: "Find containers" },
	{ kind: "writeable", label: "Find writeable items" },
	{ kind: "teleport", label: "Find teleports" },
	{ kind: "door", label: "Find doors" },
	{ kind: "corpse", label: "Find corpses" },
	{ kind: "duplicate", label: "Find duplicated items" },
	{ kind: "wallsUponWalls", label: "Find walls upon walls" },
	{ kind: "creature", label: "Find creatures (count monsters and NPCs)" },
	{ kind: "emptySpawn", label: "Find empty spawns", mapOnly: true },
];

function findEntries(inSelection: boolean): MenuEntry[] {
	return FIND_KINDS.filter((entry) => !inSelection || !entry.mapOnly).map((entry) => ({
		label: entry.label,
		action: () => mapCommands.find({ kind: entry.kind, inSelection }),
		disabled: inSelection ? noSelection : noMap,
	}));
}

const learnBorder = (mode: "selection" | "map", label: string): MenuEntry => ({
	label,
	action: () => {
		map.learnBorderMode = mode;
		map.dialog = "learnBorder";
	},
	disabled: mode === "selection" ? noSelection : noMap,
});

const quickReplace = (label: string, needsSelection = false): MenuEntry => ({
	label,
	action: () => {
		map.quickReplaceAnchorItem = 0;
		map.dialog = "quickReplace";
	},
	disabled: needsSelection ? noSelection : noMap,
});

const panelToggle = (key: "palette" | "inspector", label: string, shortcut: string): MenuEntry => ({
	label,
	keys: keyLabel(shortcut),
	checked: () => panels[key],
	action: () => (panels[key] = !panels[key]),
});

const floorLabel = (z: number) => (z === 7 ? "Floor 7 (ground level)" : z === 0 ? "Floor 0 (sky)" : `Floor ${z}`);

export function mapMenus(): { label: string; items: MenuEntry[] }[] {
	const recent: MenuEntry[] = (map.recent ?? []).slice(0, 10).map((recentMap) => ({
		label: recentMap.path.length > 60 ? "…" + recentMap.path.slice(-58) : recentMap.path,
		action: () => mapCommands.open(recentMap.path),
	}));
	const undo = map.active?.undoLabel;
	const redo = map.active?.redoLabel;
	const towns = (map.active?.towns ?? []).filter((town): town is NonNullable<typeof town> => !!town?.temple);
	return [
		{
			label: "File",
			items: [
				{ label: "New map", keys: keyLabel("new"), action: mapCommands.newMap, disabled: noClient },
				{ label: "Open map…", keys: keyLabel("open"), action: () => mapCommands.open(), disabled: noClient },
				{ label: "Save", keys: keyLabel("save"), action: () => mapCommands.save(), disabled: noMap },
				{ label: "Save as…", keys: keyLabel("saveAs"), action: () => mapCommands.save(true), disabled: noMap },
				{ label: "Close map", keys: keyLabel("close"), action: () => mapCommands.close(), disabled: noMap },
				"-",
				{
					label: "Import",
					children: [
						{
							label: "Import a map into this one…",
							action: () => (map.dialog = "import"),
							disabled: noMap,
						},
						{
							label: "Server data, items and brushes…",
							action: () => (map.dialog = "data"),
							disabled: noClient,
						},
					],
				},
				{
					label: "Export",
					children: [
						{ label: "Minimap images…", action: () => (map.dialog = "minimap"), disabled: noMap },
						{
							label: "Screenshot of the view…",
							keys: keyLabel("screenshot"),
							action: mapCommands.exportImage,
							disabled: noMap,
						},
						{
							label: "Selection as .otbm…",
							action: mapCommands.exportSelectionOTBM,
							disabled: noSelection,
						},
						{ label: "Selection as brush…", action: mapCommands.saveTerrainAsBrush, disabled: noSelection },
					],
				},
				"-",
				{
					label: "Recent maps",
					children: recent.length ? recent : [{ label: "No recent maps", disabled: () => true }],
				},
				"-",
				{ label: "Preferences…", action: () => openSettings() },
			],
		},
		{
			label: "Edit",
			items: [
				{
					label: undo ? `Undo ${undo.toLowerCase()}` : "Undo",
					keys: keyLabel("undo"),
					action: mapCommands.undo,
					disabled: () => !map.active?.canUndo,
				},
				{
					label: redo ? `Redo ${redo.toLowerCase()}` : "Redo",
					keys: keyLabel("redo"),
					action: mapCommands.redo,
					disabled: () => !map.active?.canRedo,
				},
				"-",
				{ label: "Cut", keys: keyLabel("cut"), action: mapCommands.cut, disabled: noSelection },
				{ label: "Copy", keys: keyLabel("copy"), action: mapCommands.copy, disabled: noSelection },
				{ label: "Paste", keys: keyLabel("paste"), action: mapCommands.startPaste, disabled: noMap },
				{ label: "Delete", keys: keyLabel("delete"), action: mapCommands.remove, disabled: noSelection },
				"-",
				{
					label: "Select everything on this floor",
					keys: keyLabel("selectAll"),
					action: mapCommands.selectAll,
					disabled: noMap,
				},
				{
					label: "Deselect",
					keys: "Esc",
					action: mapCommands.clearSelection,
					disabled: () => !map.canDeselect,
				},
				"-",
				{
					label: "Replace items…",
					keys: keyLabel("replace"),
					action: () => mapCommands.find({ ...selectionScope(), replace: true }),
					disabled: noMap,
				},
				quickReplace("Quick replace items (multi-item)…"),
				"-",
				{
					label: "Border options",
					children: [
						{
							label: "Border automagic",
							keys: keyLabel("automagic"),
							checked: () => !!map.settings?.automagic,
							action: mapCommands.toggleAutomagic,
						},
						"-",
						{
							label: "Borderize selection",
							keys: keyLabel("borderize"),
							action: () => mapCommands.tool("borderizeSelection"),
							disabled: noSelection,
						},
						runTool("Borderize map", "borderizeMap"),
						runTool("Randomize selection", "randomizeSelection", { needsSelection: true }),
						runTool("Randomize map", "randomizeMap"),
					],
				},
				{
					label: "Other options",
					children: [
						runTool("Remove unknown items", "removeInvalid"),
						runTool("Remove all corpses…", "removeCorpses", {
							confirm: "Remove every corpse without attributes from the map? (Ctrl+Z undoes it.)",
						}),
						runTool("Remove duplicated items…", "removeDuplicates", {
							confirm: "Remove plain stacked duplicate items across the map? (Ctrl+Z undoes it.)",
						}),
						runTool("Remove all unreachable tiles…", "removeUnreachable", {
							confirm: "This removes whole tiles nobody can see from the map. Continue?",
						}),
						runTool("Remove empty spawns", "removeEmptySpawns"),
						runTool("Clear invalid houses", "clearInvalidHouses"),
						runTool("Clear modified state", "clearModified"),
						"-",
						runTool("Clear action ids…", "clearActionIds", {
							confirm: "Remove the action id of every item on the map? (Ctrl+Z undoes it.)",
						}),
						runTool("Clear unique ids…", "clearUniqueIds", {
							confirm: "Remove the unique id of every item on the map? (Ctrl+Z undoes it.)",
						}),
						"-",
						{ label: "All map tools…", action: () => (map.dialog = "tools"), disabled: noMap },
					],
				},
			],
		},
		{
			label: "Search",
			items: [
				{
					label: "Find item…",
					keys: keyLabel("find"),
					action: () => mapCommands.find(selectionScope()),
					disabled: noMap,
				},
				{
					label: "Replace items…",
					keys: keyLabel("replace"),
					action: () => mapCommands.find({ ...selectionScope(), replace: true }),
					disabled: noMap,
				},
				"-",
				...findEntries(false),
				"-",
				{
					label: "Find on selection",
					children: findEntries(true),
				},
				"-",
				{ label: "Go to anything…", keys: keyLabel("palette"), action: () => mapCommands.commandPalette() },
			],
		},
		{
			label: "Selection",
			items: [
				{
					label: "Selection Mode",
					children: [
						{
							label: "Compensate Selection",
							checked: () => map.selection.compensate,
							action: toggleCompensateSelection,
						},
						"-",
						{
							label: "Current Floor",
							radio: true,
							checked: () => map.selection.mode === "current",
							action: () => setSelectionMode("current"),
						},
						{
							label: "Lower Floors",
							radio: true,
							checked: () => map.selection.mode === "lower",
							action: () => setSelectionMode("lower"),
						},
						{
							label: "Visible Floors",
							radio: true,
							checked: () => map.selection.mode === "visible",
							action: () => setSelectionMode("visible"),
						},
					],
				},
				"-",
				{
					label: "Select everything on this floor",
					keys: keyLabel("selectAll"),
					action: mapCommands.selectAll,
					disabled: noMap,
				},
				{
					label: "Deselect",
					keys: "Esc",
					action: mapCommands.clearSelection,
					disabled: () => !map.canDeselect,
				},
				"-",
				{
					label: "Borderize selection",
					keys: keyLabel("borderize"),
					action: () => mapCommands.tool("borderizeSelection"),
					disabled: noSelection,
				},
				runTool("Randomize selection", "randomizeSelection", { needsSelection: true }),
				"-",
				{
					label: "Find item on selection…",
					action: () => mapCommands.find({ inSelection: true }),
					disabled: noSelection,
				},
				{
					label: "Replace items on selection…",
					action: () => mapCommands.find({ inSelection: true, replace: true }),
					disabled: noSelection,
				},
				quickReplace("Quick replace items on selection…", true),
				{ label: "Find on selection", children: findEntries(true) },
				"-",
				runTool("Remove unknown items on selection", "removeInvalid", {
					inSelection: true,
					needsSelection: true,
				}),
				runTool("Remove corpses on selection", "removeCorpses", { inSelection: true, needsSelection: true }),
				runTool("Remove duplicated items on selection", "removeDuplicates", {
					inSelection: true,
					needsSelection: true,
				}),
				runTool("Remove monsters on selection", "removeMonsters", { inSelection: true, needsSelection: true }),
				runTool("Clear action ids on selection", "clearActionIds", { inSelection: true, needsSelection: true }),
				runTool("Clear unique ids on selection", "clearUniqueIds", { inSelection: true, needsSelection: true }),
				{
					label: "Count monsters on selection",
					action: () => mapCommands.find({ kind: "creature", inSelection: true }),
					disabled: noSelection,
				},
				"-",
				generateArea,
				learnBorder("selection", "Learn border from selection…"),
				{ label: "Save terrain as brush…", action: mapCommands.saveTerrainAsBrush, disabled: noSelection },
				{ label: "Save terrain as .otbm…", action: mapCommands.exportSelectionOTBM, disabled: noSelection },
			],
		},
		{
			label: "View",
			items: [
				{
					label: "Zoom",
					children: [
						{
							label: "Zoom in",
							keys: keyLabel("zoomIn"),
							action: () => mapCommands.zoom(1),
							disabled: noMap,
						},
						{
							label: "Zoom out",
							keys: keyLabel("zoomOut"),
							action: () => mapCommands.zoom(-1),
							disabled: noMap,
						},
						{
							label: "Normal zoom",
							keys: keyLabel("zoomReset"),
							action: mapCommands.zoomReset,
							disabled: noMap,
						},
					],
				},
				"-",
				toggle("lowerFloors", "Show lower floors", keyLabel("lowerFloors")),
				toggle("ghostHigher", "Ghost higher floors", keyLabel("ghostHigher")),
				toggle("shade", "Show shade (darken lower floors)"),
				toggle("onlyModified", "Only show modified tiles"),
				"-",
				toggle("grid", "Show grid", keyLabel("grid")),
				toggle("clientBox", "Show client box (what a player sees)"),
				toggle("tooltips", "Show tooltips (item ids and attributes)"),
				toggle("coords", "Show tile coordinates"),
				"-",
				toggle("ghostItems", "Ghost loose items"),
				toggle("lights", "Show light", keyLabel("lights")),
				{
					label: "Show",
					children: [
						toggle("creatures", "Creatures"),
						toggle("spawns", "Spawns"),
						toggle("labels", "Creature, house and waypoint names"),
						"-",
						toggle("houses", "Houses"),
						toggle("special", "Special (protection zones and other areas)"),
						toggle("zones", "Zones"),
						toggle("markers", "Towns, house entrances and waypoints"),
						toggle("markedItems", "Technical items (invisible stairs…)"),
						"-",
						toggle("animation", "Animation"),
						toggle("pathing", "Pathing (blocking tiles)"),
						toggle("highlightItems", "Highlight stacked items"),
					],
				},
			],
		},
		{
			label: "Navigate",
			items: [
				{
					label: "Go to position…",
					keys: keyLabel("palette"),
					action: () => mapCommands.commandPalette(),
					disabled: noMap,
				},
				{
					label: "Go to previous position",
					keys: keyLabel("previousPosition"),
					action: mapCommands.previousPosition,
					disabled: () => map.activeId === null || !map.posHistory[map.activeId]?.length,
				},
				{
					label: "Go to town temple",
					children: towns.length
						? towns.map((town) => ({
								label: town.name || `Town ${town.id}`,
								action: () => goTo(town.temple),
							}))
						: [{ label: "No towns with a temple", disabled: () => true }],
				},
				"-",
				{ label: "Floor up", keys: keyLabel("floorUp"), action: mapCommands.floorUp, disabled: noMap },
				{ label: "Floor down", keys: keyLabel("floorDown"), action: mapCommands.floorDown, disabled: noMap },
				{
					label: "Floor",
					children: Array.from({ length: MAX_FLOOR + 1 }, (_, z) => ({
						label: floorLabel(z),
						radio: true,
						checked: () => map.activeId !== null && map.floor === z,
						action: () => mapCommands.floor(z),
						disabled: noMap,
					})),
				},
			],
		},
		{
			label: "Map",
			items: [
				{
					label: "Properties and statistics",
					keys: keyLabel("mapProperties"),
					action: mapCommands.mapProperties,
					disabled: noMap,
				},
				{
					label: "Edit towns, houses and waypoints",
					action: mapCommands.showWorld,
					disabled: noMap,
				},
				{ label: "New town…", action: () => (mapCommands.showWorld(), addTown()), disabled: noMap },
				{ label: "New house", action: () => (mapCommands.showWorld(), addHouse()), disabled: noMap },
				{ label: "New waypoint…", action: () => (mapCommands.showWorld(), addWaypoint()), disabled: noMap },
				"-",
				{ label: "Map tools…", action: () => (map.dialog = "tools"), disabled: noMap },
				{
					label: "Cleanup",
					children: [
						runTool("Remove duplicated items…", "removeDuplicates", {
							confirm: "Remove plain stacked duplicate items across the map? (Ctrl+Z undoes it.)",
						}),
						runTool("Remove all empty respawns", "removeEmptySpawns"),
						runTool("Remove unknown items", "removeInvalid"),
						runTool("Clear invalid houses", "clearInvalidHouses"),
					],
				},
				{
					label: `Load warnings… (${map.activeId !== null ? warningCount(map.loadWarnings[map.activeId]).toLocaleString() : 0})`,
					action: () => (map.dialog = "warnings"),
					disabled: () => map.activeId === null || !map.loadWarnings[map.activeId]?.length,
				},
				"-",
				{
					label: "Borders",
					children: [
						learnBorder("selection", "Learn border from selection…"),
						learnBorder("map", "Auto-learn all missing borders from map…"),
					],
				},
				{
					label: "Generators",
					children: [
						generateArea,
						{
							label: "Hunt Forge (generate / expand hunt)…",
							action: () => (map.dialog = "huntforge"),
							disabled: noMap,
						},
					],
				},
				{
					label: "Convert map to client IDs",
					action: mapCommands.convertToClientIDs,
					disabled: () => noMap() || map.active?.itemMode !== "otb" || !!app.busy,
				},
				"-",
				{ label: "Server data…", action: () => (map.dialog = "data"), disabled: noClient },
			],
		},
		{
			label: "Window",
			items: [
				panelToggle("palette", "Palette panel", "togglePalette"),
				panelToggle("inspector", "Inspector panel", "toggleInspector"),
				{
					label: "Minimap",
					keys: keyLabel("minimap"),
					checked: () => panels.minimap && panels.inspector,
					action: toggleMinimap,
				},
				{
					label: "Maximize map area",
					keys: keyLabel("mapFocus"),
					checked: () => !panels.palette && !panels.inspector,
					action: toggleMapFocus,
				},
				"-",
				{
					label: "Palette",
					children: [
						{
							label: "Terrain",
							keys: keyLabel("paletteTerrain"),
							action: () => mapCommands.showPalette("terrain"),
						},
						{
							label: "Decor (doodads)",
							keys: keyLabel("paletteDecor"),
							action: () => mapCommands.showPalette("decor"),
						},
						{
							label: "Items (RAW)",
							keys: keyLabel("paletteItems"),
							action: () => mapCommands.showPalette("items"),
						},
						{
							label: "Creatures",
							keys: keyLabel("paletteCreatures"),
							action: () => mapCommands.showPalette("creatures"),
						},
						{
							label: "World (houses, waypoints, zones)",
							keys: keyLabel("paletteWorld"),
							action: mapCommands.showWorld,
						},
					],
				},
				"-",
				{ label: "Play from here", keys: keyLabel("play"), action: () => mapCommands.play(), disabled: noMap },
				{ label: "Map together…", action: () => (map.dialog = "collab") },
				"-",
				{ label: "Keyboard shortcuts", keys: keyLabel("shortcuts"), action: () => (map.dialog = "shortcuts") },
			],
		},
	];
}

/** Index (among tile items, ground excluded) of the topmost item with
 * text to read or write, or -1. */
export function readableIndex(tile: TileData | null | undefined): number {
	const items = map.items;
	if (!tile || !items) return -1;
	const ground = tile.flags & TileFlags.ground ? 1 : 0;
	for (let i = tile.ids.length - 1; i >= ground; i--) {
		const id = tile.ids[i];
		if (tile.itemFlags[i] & ItemFlags.text || items.is(id, "readable") || items.is(id, "writable"))
			return i - ground;
	}
	return -1;
}

export function openText(pos: Position, index: number): void {
	map.textItem = { pos, index };
	map.dialog = "text";
}

export interface TilePicks {
	/** The brushes of the tile's items, topmost first, each once. */
	brushes: BrushSel[];
	/** The topmost item, placed as is. */
	raw: BrushSel | null;
	/** What Ctrl+Alt+click picks: the brush of the topmost item that has
	 * one, looking under brushless items that stay on top (borders); a
	 * brushless item above that is picked as is. */
	click: BrushSel | null;
}

const rawItem = (item: TileItem): BrushSel => ({ kind: "raw", item: item.id, look: item.id, label: item.name });

export function tilePicks(info: TileInfo | null): TilePicks {
	const stack = [...(info?.items ?? [])].reverse();
	if (info?.ground) stack.push(info.ground);
	const picks: TilePicks = { brushes: [], raw: stack.length ? rawItem(stack[0]) : null, click: null };
	const seen = new Set<string>();
	for (const item of stack) {
		if (item.brush) {
			const brush = namedBrush(item.brush, item.brushKind);
			const key = `${brush.kind}:${brush.name}`;
			if (!seen.has(key)) {
				seen.add(key);
				picks.brushes.push(brush);
			}
			picks.click ??= brush;
		} else if (!item.topOrder) {
			picks.click ??= rawItem(item);
		}
	}
	picks.click ??= picks.raw;
	return picks;
}

/** Makes a brush picked from the map the brush and shows it in the library. */
export function usePick(pick: BrushSel): void {
	selectBrush(pick);
	map.side = "library";
	if (pick.kind === "raw") map.revealItem = { id: pick.item! };
	else map.revealBrush = { name: pick.name!, kind: pick.kind };
	toast(pick.kind === "raw" ? `Item: ${pick.label}` : `Brush: ${pick.label}`);
}

/**
 * The right-click menu of a tile, in the order map editors of the community
 * use (RME / v1): clipboard first, then the tile and its top item, the
 * brushes to pick from it, and the tools last.
 */
export function mapContextMenu(position: Position, tileData: TileData | null, picks: TilePicks): MenuEntry[] {
	const items = map.items;
	const top = tileData && tileData.ids.length ? tileData.ids[tileData.ids.length - 1] : 0;
	const topIndex = tileData ? tileData.ids.length - 1 - (tileData.flags & TileFlags.ground ? 1 : 0) : -1;
	const out: MenuEntry[] = [
		{ label: "Cut", keys: keyLabel("cut"), action: mapCommands.cut, disabled: noSelection },
		{ label: "Copy", keys: keyLabel("copy"), action: mapCommands.copy, disabled: noSelection },
		{ label: "Copy position", action: () => copy(fmtPos(position)) },
		{ label: "Copy position as Lua table", action: () => copy(luaPos(position)) },
		{ label: "Paste here", action: () => edit((id) => MapService.Paste(id, position)) },
		{ label: "Delete selection", keys: keyLabel("delete"), action: mapCommands.remove, disabled: noSelection },
		"-",
		{ label: "Select tile", action: () => edit((id) => MapService.SelectTiles(id, [position], false)) },
		{
			label: `Properties of tile ${fmtPos(position)}`,
			action: () => {
				panels.inspector = true;
				mapCommands.inspect(position);
			},
		},
	];
	const readable = readableIndex(tileData);
	if (readable >= 0) {
		out.push({
			label: "Read and edit text…",
			keys: "Double click",
			action: () => openText(position, readable),
		});
	}
	if (top && items) {
		out.push("-", { label: "Copy item server id", action: () => copy(String(top)) });
		if (map.active?.itemMode === "otb") {
			const clientId = items.clientId(top);
			if (clientId) out.push({ label: "Copy item client id", action: () => copy(String(clientId)) });
		}
		out.push({ label: "Copy item name", action: () => copy(items.name(top)) });
		if (topIndex >= 0) {
			out.push(
				{
					label: "Rotate item",
					action: () => edit((id) => MapService.RotateItem(id, { pos: position, index: topIndex, path: [] })),
				},
				{
					label: "Open or close door",
					action: () => edit((id) => MapService.SwitchDoor(id, position, topIndex)),
				},
			);
		}
		if (tileData && tileData.itemFlags[tileData.ids.length - 1] & ItemFlags.teleport) {
			const destination = async () => {
				const tile = await MapService.Tile(map.activeId!, position);
				return tile.items?.[tile.items.length - 1]?.ext?.dest ?? null;
			};
			out.push(
				{
					label: "Go to teleport destination",
					action: async () => {
						const dest = await destination();
						if (dest) goTo(dest);
					},
				},
				{
					label: "Copy teleport destination",
					action: async () => {
						const dest = await destination();
						if (dest) copy(fmtPos(dest));
					},
				},
			);
		}
	}
	const pickEntry = (pick: BrushSel, label: string): MenuEntry => ({
		label,
		keys: pick === picks.click ? "Ctrl+Alt+click" : undefined,
		action: () => usePick(pick),
	});
	const brushEntries: MenuEntry[] = [
		...(tileData?.creatures ?? []).map((creature): MenuEntry => ({
			label: `Use creature: ${creature.name}`,
			action: () => useCreature(creature),
		})),
		...picks.brushes.map((brush) => pickEntry(brush, `Use brush: ${brush.label}`)),
		...(picks.raw ? [pickEntry(picks.raw, `Use raw item: ${picks.raw.label}`)] : []),
	];
	const favTarget = picks.click ?? picks.raw ?? map.brush;
	if (favTarget) {
		brushEntries.push({
			label: isFavoriteBrush(favTarget)
				? `★ Remove from Favorites (${favTarget.label})`
				: `★ Add to Favorites (${favTarget.label})`,
			action: () => {
				const added = toggleFavoriteBrush(favTarget);
				toast(
					added ? `Added "${favTarget.label}" to Favorites.` : `Removed "${favTarget.label}" from Favorites.`,
				);
			},
		});
	}
	if (brushEntries.length) out.push("-", ...brushEntries);
	const house = tileData?.house;
	if (house) {
		const name = map.active?.houses?.find((candidate) => candidate?.id === house)?.name ?? `House ${house}`;
		out.push(
			"-",
			{ label: `Show ${name}`, action: () => mapCommands.focus({ kind: "house", id: house }) },
			{ label: `Paint tiles of ${name}`, action: () => selectBrush({ kind: "house", house, label: name }) },
		);
	}
	out.push(
		"-",
		{
			label: "Quick Replace Items…",
			action: () => {
				map.quickReplaceAnchorItem = top || 0;
				map.dialog = "quickReplace";
			},
		},
		{
			label: "Learn Border from Selection…",
			action: () => {
				map.learnBorderMode = "selection";
				map.dialog = "learnBorder";
			},
			disabled: noSelection,
		},
		{ label: "Save Terrain as Brush…", action: mapCommands.saveTerrainAsBrush, disabled: noSelection },
		{ label: "Save Terrain as .otbm…", action: mapCommands.exportSelectionOTBM, disabled: noSelection },
		{
			label: "Generate",
			children: [
				generateArea,
				{
					label: "Hunt Forge (Gerar / Expandir aqui)…",
					action: () => {
						map.huntForgeAnchor = position;
						map.dialog = "huntforge";
					},
				},
			],
		},
		"-",
		{ label: "Play from here", keys: keyLabel("play"), action: () => mapCommands.play(position) },
	);
	return out;
}
