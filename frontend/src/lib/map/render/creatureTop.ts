// How far the visible part of a creature reaches over its tile: names go
// there. Outfits are often drawn on a canvas larger than the creature (2x2
// sprites for a man a little taller than a tile), so its size does not tell.
import { spriteIndex, type Look } from "../data/appearances";
import type { CreatureData } from "../data/chunks";
import type { SpriteCache } from "../../render/sprites";

/** The first row of a sprite with a visible pixel (size: it has none). */
export function firstVisibleRow(pixels: Uint8ClampedArray, size: number): number {
	for (let i = 3; i < pixels.length; i += 4) if (pixels[i]) return Math.floor(i / 4 / size);
	return size;
}

const tops = new WeakMap<Look, Map<number, number>>();

/**
 * World pixels from the tile's top up to the topmost visible pixel of the
 * first frame of a look's pattern (0 when it stays in the tile), without
 * its displacement. Computed once per look and pattern; while its sprites
 * load, the top of the canvas pieces they are on.
 */
export function visibleTop(
	look: Look,
	patternX: number,
	patternY: number,
	patternZ: number,
	sprites: SpriteCache,
	size: number,
): number {
	let known = tops.get(look);
	if (!known) tops.set(look, (known = new Map()));
	const key = (patternZ * look.patternY + patternY) * look.patternX + patternX;
	const cached = known.get(key);
	if (cached !== undefined) return cached;
	const first = spriteIndex(look, 0, patternX, patternY, patternZ, 0);
	let loaded = true;
	let top = 0;
	for (let row = look.height - 1; row > 0 && !top; row--) {
		for (let column = 0; column < look.width; column++) {
			const spriteId = look.sprites[first + row * look.width + column];
			if (!spriteId) continue;
			const pixels = sprites.get(spriteId)?.pixels;
			if (!pixels) loaded = false;
			const visible = size - (pixels ? firstVisibleRow(pixels, size) : 0);
			if (visible > 0) top = Math.max(top, (row - 1) * size + visible);
		}
	}
	if (loaded) known.set(key, top);
	return top;
}

export interface CreatureLooks {
	/** Undefined: not loaded yet; null: the client has none. */
	look: Look | null | undefined;
	mount: Look | null | undefined;
}

export interface NameAnchor {
	/** World pixels the middle of the creature is left of its tile's middle. */
	left: number;
	/** World pixels its visible top is over its tile's top. */
	up: number;
}

/** Where the name of a creature goes: over what is drawn for it (see drawCreature in ../data/things);
 * itemPattern is the pattern of an item look. */
export function nameAnchor(
	creature: CreatureData,
	{ look, mount }: CreatureLooks,
	sprites: SpriteCache,
	size: number,
	itemPattern: [number, number, number] = [0, 0, 0],
): NameAnchor {
	if (!look) return { left: 0, up: 0 };
	if (creature.lookItem) {
		return { left: look.offsetX, up: visibleTop(look, ...itemPattern, sprites, size) + look.offsetY };
	}
	const direction = Math.min(creature.dir, look.patternX - 1);
	const mounted = mount && look.patternZ > 1 ? 1 : 0;
	let up = visibleTop(look, direction, 0, mounted, sprites, size);
	// Addon n (bit n-1) is drawn with pattern y n.
	for (let addon = 1; addon < look.patternY; addon++) {
		if (creature.addons & (1 << (addon - 1)))
			up = Math.max(up, visibleTop(look, direction, addon, mounted, sprites, size));
	}
	if (!mounted) return { left: look.offsetX, up: up + look.offsetY };
	// The mount is drawn back by twice its displacement, the rider by once.
	const mountTop = visibleTop(mount!, Math.min(direction, mount!.patternX - 1), 0, 0, sprites, size);
	return { left: mount!.offsetX, up: Math.max(up + mount!.offsetY, mountTop && mountTop + 2 * mount!.offsetY) };
}
