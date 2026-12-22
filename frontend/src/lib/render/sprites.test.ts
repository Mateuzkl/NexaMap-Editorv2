import { afterEach, expect, it, vi } from "vitest";
import { SpriteCache } from "./sprites";

afterEach(() => vi.unstubAllGlobals());

const BYTES = 32 * 32 * 4;

/** A cache whose generations hold `sprites` sprites; sprite n is filled with n. */
function cacheOf(sprites: number) {
	const requested: number[][] = [];
	vi.stubGlobal("fetch", async (url: string) => {
		const ids = url.split(",").map(Number);
		requested.push(ids);
		const pixels = new Uint8Array(ids.length * BYTES);
		ids.forEach((id, i) => pixels.fill(id, i * BYTES, (i + 1) * BYTES));
		return new Response(pixels, { headers: { "X-Sprite-Size": "32" } });
	});
	return { cache: new SpriteCache((ids) => ids.join(","), sprites * BYTES), requested };
}

it("drops sprites not used for two generations and loads them again", async () => {
	const { cache, requested } = cacheOf(2);
	await cache.load([1, 2]);
	await cache.load([3, 4]);
	await cache.load([5, 6]);
	expect(cache.get(1)).toBeUndefined();
	expect(cache.get(3)?.pixels[0]).toBe(3);
	await cache.load([1]);
	expect(requested.at(-1)).toEqual([1]);
	expect(cache.get(1)?.pixels[0]).toBe(1);
});

it("keeps sprites in use, without the pixels of their batch", async () => {
	const { cache, requested } = cacheOf(2);
	await cache.load([1, 2]);
	for (const id of [3, 4, 5, 6, 7]) {
		await cache.load([id]);
		expect(cache.get(1)?.pixels[0]).toBe(1);
	}
	expect(cache.get(1)!.pixels.buffer.byteLength).toBe(BYTES);
	expect(requested.flat().filter((id) => id === 1)).toHaveLength(1);
});

it("invalidates sprites of both generations", async () => {
	const { cache } = cacheOf(1);
	await cache.load([1]);
	await cache.load([2]);
	cache.invalidate([1]);
	expect(cache.get(1)).toBeUndefined();
	cache.invalidate(null);
	expect(cache.get(2)).toBeUndefined();
});
