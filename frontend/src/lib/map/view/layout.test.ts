import { describe, expect, it } from "vitest";
import { flattenMenuItems, type MenuItem } from "../../menu.svelte";
import type { MapInfo } from "../data/api";
import { forgetMap, map } from "../state.svelte";
import { goBack, goTo } from "./commands";
import { KEY_ACTIONS } from "./keys";
import { loadPanels, panels, POSITION_HISTORY_MAX, pushPosition, toggleMapFocus, toggleMinimap } from "./layout.svelte";
import { mapMenus } from "./menus";

describe("pushPosition", () => {
	it("appends, skips a repeat of the last entry and keeps the newest entries", () => {
		let history = pushPosition([], { x: 1, y: 2, z: 7 });
		history = pushPosition(history, { x: 1, y: 2, z: 7 });
		expect(history).toEqual([{ x: 1, y: 2, z: 7 }]);
		for (let i = 0; i < POSITION_HISTORY_MAX + 5; i++) history = pushPosition(history, { x: i, y: 0, z: 7 });
		expect(history).toHaveLength(POSITION_HISTORY_MAX);
		expect(history[history.length - 1]).toEqual({ x: POSITION_HISTORY_MAX + 4, y: 0, z: 7 });
	});
});

describe("loadPanels", () => {
	it("shows every panel unless stored as hidden, and ignores junk", () => {
		expect(loadPanels(null)).toEqual({ palette: true, inspector: true, minimap: true });
		expect(loadPanels("junk")).toEqual({ palette: true, inspector: true, minimap: true });
		expect(loadPanels({ palette: false, minimap: false })).toEqual({
			palette: false,
			inspector: true,
			minimap: false,
		});
	});
});

describe("panel toggles", () => {
	it("maximizes the map area and restores it; the minimap brings its panel back", () => {
		Object.assign(panels, { palette: true, inspector: true, minimap: true });
		toggleMapFocus();
		expect([panels.palette, panels.inspector]).toEqual([false, false]);
		toggleMapFocus();
		expect([panels.palette, panels.inspector]).toEqual([true, true]);

		panels.inspector = false;
		toggleMinimap();
		expect([panels.inspector, panels.minimap]).toEqual([true, true]);
		toggleMinimap();
		expect(panels.minimap).toBe(false);
		Object.assign(panels, { palette: true, inspector: true, minimap: true });
	});
});

describe("previous position", () => {
	it("records jumps per map and goes back without recording itself", () => {
		const previous = { maps: map.maps, activeId: map.activeId, cams: map.cams, posHistory: map.posHistory };
		try {
			map.maps = [{ id: 7 } as MapInfo];
			map.activeId = 7;
			map.cams = {};
			map.posHistory = {};
			goTo({ x: 100, y: 100, z: 7 }); // the first view of a map is not a jump
			expect(map.posHistory[7] ?? []).toHaveLength(0);
			goTo({ x: 200, y: 300, z: 6 });
			expect(map.posHistory[7]).toEqual([{ x: 100, y: 100, z: 7 }]);
			expect(goBack()).toBe(true);
			expect(map.floor).toBe(7);
			expect(map.posHistory[7]).toEqual([]);
			expect(goBack()).toBe(false);

			// A minimap drag: the press is one jump, the drag steps are not.
			goTo({ x: 300, y: 300, z: 7 });
			for (let x = 301; x < 340; x++) goTo({ x, y: 300, z: 7 }, 7, false);
			expect(map.posHistory[7]).toEqual([{ x: 100, y: 100, z: 7 }]);
		} finally {
			Object.assign(map, previous);
		}
	});
});

describe("forgetMap", () => {
	it("drops the camera, load warnings and position history of a closed map", () => {
		const previous = {
			maps: map.maps,
			activeId: map.activeId,
			cams: map.cams,
			posHistory: map.posHistory,
			loadWarnings: map.loadWarnings,
		};
		try {
			map.maps = [{ id: 1 } as MapInfo, { id: 2 } as MapInfo];
			map.activeId = 1;
			map.cams = { 1: { x: 0, y: 0, floor: 7, zoom: 1 }, 2: { x: 0, y: 0, floor: 7, zoom: 1 } };
			map.loadWarnings = { 1: ["a", "b"], 2: ["c"] };
			map.posHistory = { 1: [{ x: 1, y: 1, z: 7 }] };
			forgetMap(1);
			expect(map.maps.map((info) => info.id)).toEqual([2]);
			expect(map.activeId).toBe(2);
			expect(Object.keys(map.cams)).toEqual(["2"]);
			expect(Object.keys(map.loadWarnings)).toEqual(["2"]);
			expect(map.posHistory).toEqual({});
		} finally {
			Object.assign(map, previous);
		}
	});
});

describe("shortcuts", () => {
	it("gives every action a unique id and never binds one default key twice", () => {
		const ids = KEY_ACTIONS.map((action) => action.id);
		expect(new Set(ids).size).toBe(ids.length);
		const seen = new Map<string, string>();
		for (const action of KEY_ACTIONS) {
			for (const key of action.keys) {
				expect(seen.get(key), `${key} is bound to ${seen.get(key)} and ${action.id}`).toBeUndefined();
				seen.set(key, action.id);
			}
		}
	});
});

describe("map menus", () => {
	it("has the menus map editors of the community expect, in order", () => {
		expect(mapMenus().map((menu) => menu.label)).toEqual([
			"File",
			"Edit",
			"Search",
			"Selection",
			"View",
			"Navigate",
			"Map",
			"Window",
		]);
	});

	it("lists all 16 floors and the palette tabs, reachable from the command palette", () => {
		const previous = { maps: map.maps, activeId: map.activeId };
		try {
			map.maps = [{ id: 3, selection: 0 } as MapInfo];
			map.activeId = 3;
			const menus = mapMenus();
			const navigate = menus.find((menu) => menu.label === "Navigate")!;
			const floor = navigate.items.find((entry): entry is MenuItem => entry !== "-" && entry.label === "Floor");
			expect(floor?.children).toHaveLength(16);
			const flat = flattenMenuItems(menus);
			for (const label of ["Terrain", "Decor (doodads)", "Items (RAW)", "Creatures"])
				expect(flat.some((entry) => entry.label === label && entry.detail === "Window › Palette")).toBe(true);
			expect(flat.some((entry) => entry.label === "Find unique ids" && entry.detail === "Search")).toBe(true);

			const terrain = flat.find((entry) => entry.label === "Terrain")!;
			panels.palette = false;
			terrain.action();
			expect([panels.palette, map.side, map.paletteTab]).toEqual([true, "library", "terrain"]);
			map.paletteTab = null;
		} finally {
			Object.assign(map, previous);
		}
	});
});
