import { Events } from "@wailsio/runtime";
import { DialogService, WindowService, encodeBytes, errorMessage } from "../../api";
import { clamp } from "../../util/math";
import { ask, askText, choose } from "../../confirm.svelte";
import { openContextMenu, type MenuEntry } from "../../menu.svelte";
import { app, run, toast } from "../../state/app.svelte";
import { ClipboardState, ItemIdsMode, MapService, SpawnFormat, type ItemIDsChoice, type Position } from "../data/api";
import { chooseItemIds } from "../itemIds.svelte";

/** Whether two file paths name the same file (Windows paths ignore case and slash kind). */
function samePath(first: string, second: string): boolean {
	const normal = (path: string) => path.replace(/\\/g, "/").toLowerCase();
	return normal(first) === normal(second);
}
import { MAX_FLOOR } from "../constants";
import { tileToWorld, worldToTile } from "./coords";
import { whenRendered } from "../render/rendered";
import { CollabService, collab } from "../collab.svelte";
import { panTiles, startPosition, stepZoom, zoomAround } from "./camera";
import { panels, pushPosition } from "./layout.svelte";
import {
	applyChange,
	edit,
	forgetMap,
	loadMapData,
	map,
	refreshTile,
	reloadPalette,
	selectBrush,
	setCam,
	warningCount,
	type Focus,
} from "../state.svelte";

const OTBM = { name: "OTBM maps (*.otbm)", pattern: "*.otbm" };
const OTMAP = { name: "OTMAP maps (*.otmap)", pattern: "*.otmap" };
const MAPS = [{ name: "Maps (*.otbm, *.otmap)", pattern: "*.otbm;*.otmap" }, OTBM, OTMAP];
const isOTMAP = (name: string) => /\.otmap$/i.test(name);
/** Quick map tools finish before their progress window would show. */
const TOOL_PROGRESS_DELAY_MS = 250;

export function spriteSize(): number {
	return app.project?.info.features.spriteSize || 32;
}

function needClient(): boolean {
	if (!app.open) {
		toast("Open a client first: the map editor draws with its sprites.");
		return false;
	}
	return true;
}

async function afterOpen(id: number, center?: Position): Promise<void> {
	map.activeId = id;
	await loadMapData(true);
	if (!map.cams[id]) {
		const info = map.maps.find((open) => open.id === id);
		goTo(center ?? startPosition(info), id);
	}
}

export function selectionScope(): { inSelection: boolean } {
	return { inSelection: !!map.active?.selection };
}

/** Shows the backend's map:progress events in the loader (map.loading) until the returned function is called. */
function trackProgress(name: string, title?: string, cancel?: () => void): () => void {
	map.loading = { name, step: "Starting", percent: 0, title, cancel };
	return Events.On("map:progress", (event: { data: { label: string; done: number; total: number } }) => {
		const progress = event.data;
		if (map.loading)
			map.loading = {
				name,
				step: progress.label,
				percent: progress.total > 0 ? (progress.done / progress.total) * 100 : 0,
				title,
				cancel,
			};
	});
}

/** The tile at the center of a map's camera, or null before the map was shown. */
function cameraTile(id = map.activeId): Position | null {
	const camera = id === null ? undefined : map.cams[id];
	if (!camera) return null;
	const tile = worldToTile(camera.x, camera.y, camera.floor, spriteSize());
	return { x: clamp(tile.x, 0, 65535), y: clamp(tile.y, 0, 65535), z: camera.floor };
}

/**
 * Centers a map's camera on a position. `record` keeps where the camera was
 * for Navigate › Previous position; continuous moves (a minimap drag) pass
 * false after their first step so they count as one jump.
 */
export function goTo(position: Position, id = map.activeId, record = true): void {
	if (id === null) return;
	const from = record ? cameraTile(id) : null;
	if (from && (from.x !== position.x || from.y !== position.y || from.z !== position.z)) {
		map.posHistory = { ...map.posHistory, [id]: pushPosition(map.posHistory[id] ?? [], from) };
	}
	const center = tileToWorld(position, spriteSize());
	setCam(id, { x: center.x, y: center.y, floor: position.z, zoom: map.cams[id]?.zoom ?? 1 });
}

/** Jumps back to where the camera was before the last jump (does not record itself). */
export function goBack(id = map.activeId): boolean {
	if (id === null) return false;
	const history = map.posHistory[id] ?? [];
	const back = history[history.length - 1];
	if (!back) return false;
	map.posHistory = { ...map.posHistory, [id]: history.slice(0, -1) };
	const center = tileToWorld(back, spriteSize());
	setCam(id, { x: center.x, y: center.y, floor: back.z, zoom: map.cams[id]?.zoom ?? 1 });
	return true;
}

export const mapCommands = {
	async convertToClientIDs() {
		const id = map.activeId;
		if (id === null) return;
		const change = await run("Converting map to client IDs", () => MapService.ConvertMapToClientIDs(id), {
			modal: true,
		});
		if (!change) return;
		applyChange(id, change);
		await loadMapData(true);
		toast(`Converted ${change.count.toLocaleString()} item IDs. Save the map to keep the change.`, "success");
	},

	async play(position?: Position) {
		const id = map.activeId;
		if (id === null || !map.items) return;
		const camera = map.cam;
		const start = position ??
			map.hover ?? { ...worldToTile(camera.x, camera.y, camera.floor, spriteSize()), z: camera.floor };
		if (await WindowService.PlayWindowOpen().catch(() => false)) {
			void WindowService.OpenPlayWindow(id, start.x, start.y, start.z);
			return;
		}
		map.play = start;
	},

	exitPlay(position: Position) {
		map.play = null;
		map.player = null;
		goTo(position);
	},

	stopPlay() {
		const position = map.player ?? map.play;
		if (position) mapCommands.exitPlay(position);
	},

	popOutPlay(position: Position) {
		const id = map.activeId;
		map.play = null;
		map.player = null;
		if (id === null) return;
		goTo(position);
		void WindowService.OpenPlayWindow(id, position.x, position.y, position.z);
	},

	async setMode(mode: "objects" | "map") {
		map.mode = mode;
		if (mode === "map") await loadMapData();
	},

	async newMap() {
		if (!needClient()) return;
		try {
			const itemIds = await chooseItemIds({ title: "New map", name: "", plan: await MapService.PlanItemIDs("") });
			if (!itemIds) return;
			// Servers on client ids (no items.otb) keep monsters and NPCs in separate files.
			const separate = itemIds.mode === ItemIdsMode.ModeClient;
			const info = await MapService.NewMap({
				width: 2048,
				height: 2048,
				spawnFormat: separate ? SpawnFormat.SpawnsSeparate : SpawnFormat.SpawnsSingle,
				description: "",
				fill: "",
				itemIds,
			});
			await mapCommands.created(info.id);
		} catch (err) {
			toast(errorMessage(err), "error");
		}
	},

	/** Opens a map; askItemIds asks for its item ids even when the map file or the earlier choice decides them. */
	async open(path = "", askItemIds = false) {
		if (!needClient()) return;
		if (!path) {
			const paths = await DialogService.OpenFiles("openMap", "Open map", MAPS, false);
			if (!paths?.length) return;
			path = paths[0];
		}
		const name = path.split(/[\\/]/).pop() ?? path;
		// A map open already keeps its item ids: the backend only shows it.
		let itemIds: ItemIDsChoice | null = { mode: "" as ItemIdsMode, otbPath: "" };
		try {
			if (!map.maps.some((open) => samePath(open.path, path))) {
				const plan = await MapService.PlanItemIDs(path);
				// The map file or the earlier choice for the map decides: no question.
				itemIds =
					plan.settled && !askItemIds
						? { mode: plan.mode, otbPath: "" }
						: await chooseItemIds({ title: "Open map", name, plan });
			}
		} catch (err) {
			toast(errorMessage(err), "error");
			return;
		}
		if (!itemIds) return;
		const stopProgress = trackProgress(name);
		const started = performance.now();
		try {
			const opened = await MapService.OpenMap(path, itemIds);
			stopProgress();
			map.loading = { name, step: "Preparing the view", percent: 98 };
			await loadMapData(!map.items);
			if (!map.maps.some((open) => open.id === opened.info.id)) map.maps = [...map.maps, opened.info];
			await afterOpen(opened.info.id);
			// The loader stays until the first view is drawn, not on a black map.
			map.loading = { name, step: "Drawing the map", percent: 99 };
			await whenRendered(opened.info.id);
			const warnings = (opened.warnings ?? []).filter((warning): warning is string => !!warning);
			map.loadWarnings = { ...map.loadWarnings, [opened.info.id]: warnings };
			const took = `${((performance.now() - started) / 1000).toFixed(1)} s`;
			if (warnings.length) {
				const show = () => ((map.activeId = opened.info.id), (map.dialog = "warnings"));
				const count = warningCount(warnings);
				toast(
					`Opened ${opened.info.name} in ${took} with ${count.toLocaleString()} warning${count > 1 ? "s" : ""}.`,
					"info",
					12000,
					undefined,
					{ label: "Show warnings", run: show },
				);
			} else toast(`Opened ${opened.info.name} in ${took}.`, "success");
		} catch (err) {
			toast(errorMessage(err), "error");
		} finally {
			stopProgress();
			map.loading = null;
		}
	},

	/** Joins a map shared by another editor (an invite code or an address); true when joined. */
	async join(code: string, password = "", name = "", fingerprint = ""): Promise<boolean> {
		if (!needClient()) return false;
		const title = "Joining a shared map";
		const stopProgress = trackProgress(code.startsWith("ots:") ? "Invite code" : code, title, () => {
			void CollabService.CancelJoin();
		});
		try {
			const info = await CollabService.Join({ code, password, name, fingerprint });
			stopProgress();
			map.mode = "map";
			map.loading = { name: info.name, step: "Preparing the view", percent: 98, title };
			await loadMapData(!map.items);
			if (!map.maps.some((open) => open.id === info.id)) map.maps = [...map.maps, info];
			await afterOpen(info.id);
			map.loading = { name: info.name, step: "Drawing the map", percent: 99, title };
			await whenRendered(info.id);
			toast(`Joined ${info.name}. Edits of everyone show live.`, "success");
			return true;
		} catch (err) {
			const message = errorMessage(err);
			if (message !== "canceled") toast(message, "error", 10000);
			return false;
		} finally {
			stopProgress();
			map.loading = null;
		}
	},

	async created(id: number) {
		await loadMapData();
		await afterOpen(id);
	},

	async save(as = false): Promise<boolean> {
		if (map.activeId === null) return false;
		return mapCommands.saveMap(map.activeId, as);
	},

	async saveMap(targetId: number, as = false): Promise<boolean> {
		const target = map.maps.find((open) => open.id === targetId);
		if (!target) return false;
		let path = target.path;
		if (as || !path) {
			// The format follows the extension; the map's own format is offered first.
			path = await DialogService.SaveFile(
				"saveMap",
				`Save map (${target.name})`,
				target.name,
				isOTMAP(target.name) ? [OTMAP, OTBM] : [OTBM, OTMAP],
			);
			if (!path) return false;
		}
		const name = path.split(/[\\/]/).pop() ?? path;
		const title = "Saving map";
		const stopProgress = trackProgress(name, title);
		try {
			const change = await MapService.SaveMap(target.id, path);
			stopProgress();
			map.loading = { name, step: "Reloading the item data", percent: 100, title };
			applyChange(target.id, change);
			await loadMapData();
			toast(`Saved ${change.info.name}.`, "success");
			return true;
		} catch (err) {
			toast(errorMessage(err), "error");
			return false;
		} finally {
			stopProgress();
			map.loading = null;
		}
	},

	/** Closes the map and opens it again, asking for its item ids. */
	async reopenWithItemIds(id = map.activeId) {
		const target = map.maps.find((open) => open.id === id);
		if (!target?.path) return;
		await mapCommands.close(target.id);
		if (map.maps.some((open) => open.id === target.id)) return;
		await mapCommands.open(target.path, true);
	},

	async close(id = map.activeId) {
		const closing = map.maps.find((open) => open.id === id);
		if (!closing) return;
		const shared = collab.mapId === closing.id;
		if (shared && collab.role === "guest") {
			const ok = await ask({
				title: "Shared map",
				message: `Leave the session and close ${closing.name}? Your copy of the map is not saved.`,
				ok: "Leave",
			});
			if (!ok) return;
		} else if (shared && collab.others.length) {
			const ok = await ask({
				title: "Shared map",
				message: `Closing ${closing.name} ends the session for the ${collab.others.length} other mapper${collab.others.length > 1 ? "s" : ""}. Close it?`,
				ok: "End session",
			});
			if (!ok) return;
		}
		if (closing.changed && !(shared && collab.role === "guest")) {
			const choice = await choose({
				title: "Unsaved Map",
				message: `Do you want to save changes to ${closing.name} before closing?`,
				ok: "Save",
				alt: "Don't Save",
			});
			if (!choice) return;
			if (choice === "ok" && !(await mapCommands.saveMap(closing.id))) return;
		}
		await MapService.CloseMap(closing.id);
		forgetMap(closing.id);
		map.inspect = null;
		map.tile = null;
		map.focus = null;
	},

	async historyMenu(event: MouseEvent) {
		const id = map.activeId;
		if (id === null) return;
		const at = {
			clientX: event.clientX,
			clientY: event.clientY,
			preventDefault() {},
			stopPropagation() {},
		} as MouseEvent;
		const history = await MapService.History(id);
		const undo = (history?.undo ?? []).filter((step) => !!step);
		const redo = (history?.redo ?? []).filter((step) => !!step);
		const steps = async (count: number, back: boolean) => {
			for (let i = 0; i < count; i++)
				applyChange(id, back ? await MapService.Undo(id) : await MapService.Redo(id));
		};
		const items: MenuEntry[] = [];
		// Newest first: redo steps (faded in the label), then what is applied.
		for (let i = redo.length - 1; i >= 0; i--)
			items.push({ label: `↻ ${redo[i].label} · ${redo[i].tiles} tiles`, action: () => steps(i + 1, false) });
		if (redo.length) items.push("-");
		for (let i = undo.length - 1; i >= 0; i--)
			items.push({
				label: `${i === undo.length - 1 ? "● " : ""}${undo[i].label} · ${undo[i].tiles} tiles`,
				action: () => steps(undo.length - 1 - i, true),
			});
		items.push("-", {
			label: "The map as opened",
			action: () => steps(undo.length, true),
			disabled: () => !undo.length,
		});
		openContextMenu(at, items.slice(0, 60));
	},

	undo: () => edit((id) => MapService.Undo(id)),
	redo: () => edit((id) => MapService.Redo(id)),

	async copy() {
		const id = map.activeId;
		if (id === null) return;
		try {
			const selMinZ = map.active?.selMin.z;
			const selMaxZ = map.active?.selMax.z;
			const count = await MapService.CopyAt(id, map.floor);
			map.clipboardRev++;
			const floors =
				selMinZ !== undefined && selMaxZ !== undefined && selMinZ !== selMaxZ
					? ` (floors ${selMinZ}–${selMaxZ})`
					: "";
			toast(`Copied ${count} tile${count === 1 ? "" : "s"}${floors}.`);
		} catch (err) {
			toast(errorMessage(err), "error");
		}
	},
	async cut() {
		const selMinZ = map.active?.selMin.z;
		const selMaxZ = map.active?.selMax.z;
		const change = await edit((id) => MapService.CutAt(id, map.floor));
		if (change) {
			map.clipboardRev++;
			const floors =
				selMinZ !== undefined && selMaxZ !== undefined && selMinZ !== selMaxZ
					? ` (floors ${selMinZ}–${selMaxZ})`
					: "";
			toast(`Cut ${change.count} tile${change.count === 1 ? "" : "s"}${floors}.`);
		}
	},
	async startPaste() {
		const id = map.activeId;
		if (id === null) return;
		try {
			const state = await MapService.ClipboardState(id);
			if (state === ClipboardState.ClipboardEmpty) {
				toast("The clipboard is empty: copy a selection first.");
				return;
			}
			if (state === ClipboardState.ClipboardMatch) {
				const plan = await run("Matching items", () => MapService.MatchClipboard(id));
				if (!plan) return;
				map.match = { plan, mapId: id };
				map.dialog = "matchItems";
				return;
			}
			map.pasting = true;
			map.tool = "select";
		} catch (err) {
			toast(errorMessage(err), "error");
		}
	},
	remove: () => edit((id) => MapService.DeleteSelection(id)),
	selectAll: () => edit((id) => MapService.SelectAll(id, map.floor)),
	clearSelection: () => edit((id) => MapService.ClearSelection(id)),

	/** Runs a map tool; the progress window shows when it takes longer than TOOL_PROGRESS_DELAY_MS. */
	async tool(name: string, inSelection = false, title = "Running map tool") {
		const mapName = map.active?.name ?? "";
		let hideProgress = (): void => {};
		const showProgress = setTimeout(() => {
			const stopProgress = trackProgress(mapName, title);
			hideProgress = () => {
				stopProgress();
				map.loading = null;
			};
		}, TOOL_PROGRESS_DELAY_MS);
		try {
			const change = await edit((id) => MapService.Tool(id, name, inSelection));
			if (change && change.count >= 0 && name !== "clearModified")
				toast(`${change.count.toLocaleString()} changed.`);
		} finally {
			clearTimeout(showProgress);
			hideProgress();
		}
	},

	floor(z: number) {
		const id = map.activeId;
		if (id === null) return;
		setCam(id, { floor: clamp(z, 0, MAX_FLOOR) });
	},
	floorUp: () => mapCommands.floor(map.floor - 1),
	floorDown: () => mapCommands.floor(map.floor + 1),

	zoom(step: number, anchor?: { x: number; y: number; w: number; h: number }) {
		const id = map.activeId;
		if (id === null) return;
		const camera = map.cam;
		const next = stepZoom(camera.zoom, step);
		if (anchor) {
			const pixelRatio = window.devicePixelRatio || 1;
			const offsetX = (anchor.x - anchor.w / 2) / pixelRatio;
			const offsetY = (anchor.y - anchor.h / 2) / pixelRatio;
			setCam(id, { zoom: next, ...zoomAround(camera.x, camera.y, camera.zoom, next, offsetX, offsetY) });
		} else setCam(id, { zoom: next });
	},
	zoomReset: () => map.activeId !== null && setCam(map.activeId, { zoom: 1 }),

	pan(dx: number, dy: number) {
		const id = map.activeId;
		if (id === null) return;
		const tileSize = spriteSize();
		const zoom = map.cam.zoom;
		setCam(id, { x: map.cam.x + panTiles(dx, zoom) * tileSize, y: map.cam.y + panTiles(dy, zoom) * tileSize });
	},

	eraser() {
		selectBrush({ kind: "eraser", label: "Eraser" });
	},

	async toggleAutomagic() {
		const settings = map.settings;
		if (!settings) return;
		const next = { ...settings, automagic: !settings.automagic };
		await MapService.SetEditorSettings(next);
		map.settings = next;
		toast(
			next.automagic ? "Automatic borders and walls are on." : "Automatic borders and walls are off.",
			"info",
			2000,
			"automagic",
		);
	},

	inspect(position: Position | null) {
		map.inspect = position;
		map.focus = position ? { kind: "tile" } : null;
		void refreshTile();
	},

	focus(focus: Focus | null) {
		map.focus = focus;
	},

	find(preset: { ids?: number[]; kind?: string; inSelection?: boolean; replace?: boolean } | null = null) {
		if (map.activeId === null) return;
		map.findPreset = preset;
		map.findOpen = true;
		// Results show in the right panel.
		panels.inspector = true;
	},

	async saveTerrainAsBrush() {
		const id = map.activeId;
		if (id === null || !map.active?.selection) {
			toast("Select terrain tiles on the map first.", "info");
			return;
		}
		const name = await askText({
			title: "Save Terrain as Brush",
			label: "Terrain name (saved to Saved Terrains collection)",
			value: `terrain_${Math.round(map.cam.x)}_${Math.round(map.cam.y)}`,
			ok: "Save",
		});
		if (!name?.trim()) return;
		try {
			await MapService.DoodadFromSelection(id, name.trim(), ["Saved Terrains"]);
			await reloadPalette();
			toast(`Saved terrain "${name.trim()}" in Decor › Saved Terrains.`, "success");
		} catch (err) {
			toast(errorMessage(err), "error");
		}
	},

	async exportSelectionOTBM() {
		const id = map.activeId;
		if (id === null || !map.active?.selection) {
			toast("Select terrain tiles on the map first.", "info");
			return;
		}
		const path = await DialogService.SaveFile("saveTerrainOtbm", "Save Terrain (.otbm)", "terrain.otbm", [OTBM]);
		if (!path) return;
		try {
			const saved = await MapService.ExportSelectionOTBM(id, path);
			toast(`Saved terrain to ${saved}`, "success");
		} catch (err) {
			toast(errorMessage(err), "error");
		}
	},

	commandPalette(text = "") {
		map.command = text;
	},

	/** Shows a tab of the brush palette (RME: Window › Palette), opening the panel if hidden. */
	showPalette(tab: "terrain" | "decor" | "items" | "creatures") {
		panels.palette = true;
		map.side = "library";
		map.paletteTab = tab;
	},

	/** Shows the World panel: towns, houses, waypoints, zones and area flags. */
	showWorld() {
		panels.palette = true;
		map.side = "world";
	},

	/** Map › Properties and statistics, shown in the inspector. */
	mapProperties() {
		if (map.activeId === null) return;
		panels.inspector = true;
		map.side = "world";
		map.focus = { kind: "map" };
	},

	previousPosition() {
		if (!goBack()) toast("No previous position on this map yet.");
	},

	/** Paints a tile flag (protection zone, no PvP...), like RME's zone toolbar. */
	flagBrush(flag: number, label: string) {
		selectBrush({ kind: "flag", flag, label });
	},

	async exportImage() {
		const canvas = document.querySelector<HTMLCanvasElement>("canvas.map-gl");
		if (!canvas) return;
		const path = await DialogService.SaveFile(
			"screenshot",
			"Save screenshot",
			`${map.active?.name.replace(/\.otbm$/i, "") ?? "map"}.png`,
			[{ name: "PNG image (*.png)", pattern: "*.png" }],
		);
		if (!path) return;
		canvas.toBlob(async (blob) => {
			if (!blob) return;
			try {
				const bytes = new Uint8Array(await blob.arrayBuffer());
				await MapService.SaveImage(path, encodeBytes(bytes));
				toast("Screenshot saved.", "success");
			} catch (err) {
				toast(errorMessage(err), "error");
			}
		}, "image/png");
	},
};
