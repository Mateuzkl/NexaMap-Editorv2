<script lang="ts" module>
	const NONE: MountProps = {
		offsetX: 0,
		offsetY: 0,
		hasBones: false,
		bones: [0, 1, 2, 3].map(() => ({ x: 0, y: 0 })),
	};
</script>

<script lang="ts">
	import type { Thing } from "../../lib/api";
	import { compose } from "../../lib/render/compose";
	import {
		outfitFrame,
		placeImages,
		placeMounted,
		sceneTiles,
		type MountClient,
		type MountProps,
	} from "../../lib/render/mountScene";
	import { addonRows, type OutfitColors } from "../../lib/render/outfit";
	import { spriteCache } from "../../lib/render/sprites";
	import { frameGroupAt } from "../../lib/thing";
	import { app } from "../../lib/state/app.svelte";

	let {
		mount,
		mountEdit,
		rider,
		riderEdit,
		direction,
		client,
		walking,
		improved,
		time,
		addons,
		colors,
		maxWidth,
		maxHeight,
		zoom = $bindable(1),
	}: {
		mount: Thing | null;
		mountEdit: MountProps | null;
		rider: Thing | null;
		riderEdit: MountProps | null;
		direction: number;
		client: MountClient;
		walking: boolean;
		improved: boolean;
		time: number;
		addons: boolean;
		colors: OutfitColors;
		maxWidth: number;
		maxHeight: number;
		/** Screen pixels per pixel of a 32 px tile. */
		zoom?: number;
	} = $props();

	let canvas = $state<HTMLCanvasElement>();
	let loaded = $state(0);

	const mountKey = $derived(mount ? outfitFrame(mount, time, { walking, improved }) : { group: 0, frame: 0 });
	const riderKey = $derived(rider ? outfitFrame(rider, time, { walking, improved }) : { group: 0, frame: 0 });
	// Numbers, so that a tick that shows the same frames draws nothing.
	const mountGroupIndex = $derived(mountKey.group);
	const mountFrame = $derived(mountKey.frame);
	const riderGroupIndex = $derived(riderKey.group);
	const riderFrame = $derived(riderKey.frame);
	const mountGroup = $derived(frameGroupAt(mount, mountGroupIndex));
	const riderGroup = $derived(frameGroupAt(rider, riderGroupIndex));
	const tiles = $derived(sceneTiles([mountGroup, riderGroup]));
	const fitted = $derived(
		Math.max(1, Math.floor(Math.min(maxWidth / (tiles.columns * 32), maxHeight / (tiles.rows * 32)))),
	);
	$effect(() => {
		zoom = fitted;
	});

	$effect(() => {
		void app.rev;
		const ids = [...(mountGroup?.sprites ?? []), ...(riderGroup?.sprites ?? [])];
		let stale = false;
		spriteCache.load(ids).then(
			() => !stale && loaded++,
			() => {},
		);
		return () => (stale = true);
	});

	$effect(() => {
		void loaded;
		if (!canvas) return;
		const size = spriteCache.size;
		const scale = size / 32;
		const get = (id: number) => spriteCache.get(id)?.pixels;
		const at = placeMounted({
			mount: mountEdit ?? NONE,
			rider: riderEdit ?? NONE,
			mountWidth: mountGroup?.width ?? 1,
			riderWidth: riderGroup?.width ?? 1,
			direction,
			client: mountEdit ? client : "otclient",
		});
		const images: { image: ImageData; x: number; y: number }[] = [];
		// Textures hang from their bottom-right tile, which is the creature's.
		const add = (image: ImageData, [x, y]: [number, number]) =>
			images.push({
				image,
				x: (tiles.x + 1) * size - image.width + x * scale,
				y: (tiles.y + 1) * size - image.height + y * scale,
			});
		if (mountGroup) {
			const pos = { layer: 0, x: Math.min(direction, mountGroup.patternX - 1), y: 0, z: 0, frame: mountFrame };
			add(compose(mountGroup, mountGroup.sprites, size, { pos }, get), at.mount);
		}
		if (riderGroup) {
			const pos = {
				layer: 0,
				x: Math.min(direction, riderGroup.patternX - 1),
				y: 0,
				z: mountGroup && riderGroup.patternZ > 1 ? 1 : 0,
				frame: riderFrame,
			};
			const rows = addons ? addonRows(riderGroup.patternY) : [];
			add(compose(riderGroup, riderGroup.sprites, size, { pos, addons: rows, colors }, get), at.rider);
		}
		const image = placeImages(images, tiles.columns * size, tiles.rows * size);
		canvas.width = image.width;
		canvas.height = image.height;
		canvas.getContext("2d")!.putImageData(image, 0, 0);
	});
</script>

<div
	class="scene"
	style="--tile:{32 * fitted}px;width:{tiles.columns * 32 * fitted}px;height:{tiles.rows * 32 * fitted}px"
>
	<div class="here" style="left:{tiles.x * 32 * fitted}px;top:{tiles.y * 32 * fitted}px"></div>
	<canvas bind:this={canvas} class="pixel"></canvas>
</div>

<style>
	.scene {
		position: relative;
		flex: none;
		background-color: #6d6d6d;
		background-image:
			linear-gradient(to right, rgba(0, 0, 0, 0.35) 1px, transparent 1px),
			linear-gradient(to bottom, rgba(0, 0, 0, 0.35) 1px, transparent 1px);
		background-size: var(--tile) var(--tile);
		pointer-events: none;
	}
	.here {
		position: absolute;
		width: var(--tile);
		height: var(--tile);
		background: rgba(80, 220, 120, 0.28);
		box-shadow: inset 0 0 0 1px rgba(120, 255, 160, 0.9);
	}
	canvas {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
	}
</style>
