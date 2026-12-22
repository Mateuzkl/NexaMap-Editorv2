import { describe, expect, it } from "vitest";
import { firstVisibleRow, nameAnchor, visibleTop } from "./creatureTop";
import type { Look } from "../data/appearances";
import type { CreatureData } from "../data/chunks";
import type { SpriteCache } from "../../render/sprites";

const SIZE = 32;

/** A sprite whose first visible row is `row` (SIZE: empty). */
function sprite(row: number): Uint8ClampedArray {
	const pixels = new Uint8ClampedArray(SIZE * SIZE * 4);
	if (row < SIZE) pixels[(row * SIZE + 5) * 4 + 3] = 255;
	return pixels;
}

function cache(rows: Record<number, number>): SpriteCache {
	return {
		get: (id: number) => (id in rows ? { pixels: sprite(rows[id]) } : undefined),
	} as unknown as SpriteCache;
}

/** One frame, `height` sprites tall, one direction, numbered from the bottom: 1, 2... (0: no sprite). */
function look(sprites: number[], change: Partial<Look> = {}): Look {
	return {
		width: 1,
		height: sprites.length,
		layers: 1,
		patternX: 1,
		patternY: 1,
		patternZ: 1,
		frames: 1,
		offsetX: 0,
		offsetY: 0,
		sprites,
		...change,
	} as Look;
}

const creature = (change: Partial<CreatureData> = {}) =>
	({ dir: 2, addons: 0, mount: 0, lookType: 1, lookItem: 0, ...change }) as CreatureData;

describe("visibleTop", () => {
	it("finds the first row with a visible pixel", () => {
		expect(firstVisibleRow(sprite(7), SIZE)).toBe(7);
		expect(firstVisibleRow(sprite(SIZE), SIZE)).toBe(SIZE);
	});

	it("measures the creature, not its canvas", () => {
		expect(visibleTop(look([1, 2]), 0, 0, 0, cache({ 1: 0, 2: 28 }), SIZE)).toBe(4);
		expect(visibleTop(look([1, 2, 3]), 0, 0, 0, cache({ 1: 0, 2: 0, 3: 10 }), SIZE)).toBe(54);
	});

	it("skips empty pieces and stays at the tile for small creatures", () => {
		expect(visibleTop(look([1, 0]), 0, 0, 0, cache({ 1: 10 }), SIZE)).toBe(0);
		expect(visibleTop(look([1, 2]), 0, 0, 0, cache({ 1: 0, 2: SIZE }), SIZE)).toBe(0);
	});

	it("takes the canvas while sprites load, then the pixels", () => {
		const tall = look([1, 2]);
		expect(visibleTop(tall, 0, 0, 0, cache({ 1: 0 }), SIZE)).toBe(32);
		expect(visibleTop(tall, 0, 0, 0, cache({ 1: 0, 2: 20 }), SIZE)).toBe(12);
	});

	it("reads the sprites of a pattern once", () => {
		const tall = look([1, 2]);
		visibleTop(tall, 0, 0, 0, cache({ 1: 0, 2: 20 }), SIZE);
		expect(visibleTop(tall, 0, 0, 0, cache({}), SIZE)).toBe(12);
	});
});

describe("nameAnchor", () => {
	it("follows the displacement of the outfit", () => {
		const anchor = nameAnchor(
			creature(),
			{ look: look([1, 2], { offsetX: 8, offsetY: 6 }), mount: null },
			cache({ 1: 0, 2: 28 }),
			SIZE,
		);
		expect(anchor).toEqual({ left: 8, up: 10 });
	});

	it("clears an addon taller than the outfit only when it is worn", () => {
		const outfit = look([1, 0], { patternY: 2, sprites: [1, 0, 3, 4] });
		const sprites = cache({ 1: 0, 3: 0, 4: 30 });
		expect(nameAnchor(creature(), { look: outfit, mount: null }, sprites, SIZE).up).toBe(0);
		expect(nameAnchor(creature({ addons: 1 }), { look: outfit, mount: null }, sprites, SIZE).up).toBe(2);
	});

	it("clears a mount taller than its rider", () => {
		const rider = look([1], { patternZ: 2, sprites: [1, 1] });
		const mount = look([1, 2], { offsetY: 3 });
		const sprites = cache({ 1: 0, 2: 24 });
		expect(nameAnchor(creature({ mount: 9 }), { look: rider, mount }, sprites, SIZE).up).toBe(14);
	});

	it("measures the pattern an item look is drawn with", () => {
		const item = look([1, 2], { patternX: 2, sprites: [1, 2, 1, 3] });
		const sprites = cache({ 1: 0, 2: 0, 3: 24 });
		const looks = { look: item, mount: null };
		expect(nameAnchor(creature({ lookItem: 5 }), looks, sprites, SIZE, [0, 0, 0]).up).toBe(32);
		expect(nameAnchor(creature({ lookItem: 5 }), looks, sprites, SIZE, [1, 0, 0]).up).toBe(8);
	});

	it("stays over the tile without a look", () => {
		expect(nameAnchor(creature(), { look: null, mount: null }, cache({}), SIZE)).toEqual({ left: 0, up: 0 });
	});
});
