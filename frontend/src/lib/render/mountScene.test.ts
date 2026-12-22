import { describe, expect, it } from "vitest";
import type { Thing } from "../api";
import {
	editedPoint,
	applyMountProps,
	hasNegativeBones,
	mountProps,
	offsetForMountAt,
	outfitFrame,
	placeImages,
	placeMounted,
	type MountProps,
	type Placement,
} from "./mountScene";

class FakeImageData {
	data: Uint8ClampedArray;
	constructor(
		public width: number,
		public height: number,
	) {
		this.data = new Uint8ClampedArray(width * height * 4);
	}
}
(globalThis as { ImageData?: unknown }).ImageData ??= FakeImageData;

const props = (offsetX = 0, offsetY = 0, bones: [number, number] | null = null): MountProps => ({
	offsetX,
	offsetY,
	hasBones: !!bones,
	bones: [0, 1, 2, 3].map(() => ({ x: bones?.[0] ?? 0, y: bones?.[1] ?? 0 })),
});

const place = (change: Partial<Placement>): Placement => ({
	mount: props(),
	rider: props(),
	mountWidth: 2,
	riderWidth: 2,
	direction: 2,
	client: "astra",
	...change,
});

describe("placeMounted", () => {
	it("moves the mount twice and the rider once by a positive offset", () => {
		for (const client of ["astra", "otclient"] as const)
			expect(placeMounted(place({ client, mount: props(8, 5), rider: props(3, 3) }))).toEqual({
				mount: [-16, -10],
				rider: [-8, -5],
			});
	});

	it("moves a negative mount once in Astra and leaves the rider at its own offset", () => {
		expect(placeMounted(place({ mount: props(-10, 4), rider: props(8, 8) }))).toEqual({
			mount: [10, -4],
			rider: [-8, -8],
		});
	});

	it("draws the rider at its own offset in Astra when only that one is negative", () => {
		expect(placeMounted(place({ mount: props(8, 8), rider: props(-2, 6) }))).toEqual({
			mount: [-16, -16],
			rider: [2, -6],
		});
	});

	it("keeps moving twice for negative offsets in OTClient", () => {
		expect(placeMounted(place({ client: "otclient", mount: props(-10, 4), rider: props(8, 8) }))).toEqual({
			mount: [20, -8],
			rider: [10, -4],
		});
	});

	it("moves mount and rider together by a positive offset in the DLL, and splits them by a negative one", () => {
		const rider = props(8, 8, [20, 20]);
		expect(placeMounted(place({ client: "dll", mount: props(6, 4, [1, 1]), rider }))).toEqual({
			mount: [-6, -4],
			rider: [-6, -4],
		});
		expect(placeMounted(place({ client: "dll", mount: props(-10, -10), rider }))).toEqual({
			mount: [10, 10],
			rider: [-8, -8],
		});
		expect(offsetForMountAt([-7, -3], place({ client: "dll" }))).toEqual([7, 3]);
	});

	it("keeps a stored axis outside the limits until it is edited", () => {
		expect(editedPoint({ x: 4, y: -5 }, 6, -5, 0, 100)).toEqual({ x: 6, y: -5 });
		expect(editedPoint({ x: 4, y: -5 }, 4, -6, 0, 100)).toEqual({ x: 4, y: 0 });
		expect(editedPoint({ x: 4, y: 300 }, -200, 300, -100, 100)).toEqual({ x: -100, y: 300 });
	});

	it("adds the bones only when both have them, plus 32 px per tile of width between them", () => {
		const mount = props(0, 0, [5, 6]);
		expect(placeMounted(place({ mount })).mount).toEqual([0, 0]);
		expect(placeMounted(place({ mount, rider: props(0, 0, [20, 10]) })).mount).toEqual([15, 4]);
		expect(placeMounted(place({ mount, rider: props(0, 0, [20, 10]), riderWidth: 1 })).mount).toEqual([47, 36]);
	});

	it("reads negative bones unsigned, as the clients do", () => {
		const mount = props(0, 0, [-1, 0]);
		expect(hasNegativeBones(mount)).toBe(true);
		expect(placeMounted(place({ mount, rider: props(0, 0, [0, 0]) })).mount[0]).toBe(-65535);
	});
});

describe("offsetForMountAt", () => {
	it("finds the offset that draws the mount there", () => {
		const bones = { mount: props(0, 0, [4, 4]), rider: props(0, 0, [9, 1]) };
		for (const client of ["astra", "otclient"] as const)
			for (const base of [place({ client }), place({ client, ...bones })])
				for (let x = -12; x <= 12; x++)
					for (let y = -12; y <= 12; y++) {
						const [offsetX, offsetY] = offsetForMountAt([x, y], base);
						const at = placeMounted({ ...base, mount: { ...base.mount, offsetX, offsetY } }).mount;
						// An offset that moves twice only reaches every other pixel.
						expect(Math.abs(at[0] - x)).toBeLessThanOrEqual(1);
						expect(Math.abs(at[1] - y)).toBeLessThanOrEqual(1);
						if (client === "astra" && (offsetX < 0 || offsetY < 0)) expect(at).toEqual([x, y]);
					}
	});
});

describe("props", () => {
	const thing = (change: object) =>
		({
			hasOffset: false,
			offsetX: 9,
			offsetY: 9,
			hasBones: false,
			bones: [],
			ground: true,
			...change,
		}) as unknown as Thing["props"];

	it("reads an offset that is off as zero", () => {
		expect(mountProps(thing({}))).toEqual(props());
	});

	it("writes back what it edits and nothing else", () => {
		const target = thing({});
		applyMountProps(target, props(-4, 0, [1, 2]));
		expect(target).toMatchObject({ hasOffset: true, offsetX: -4, offsetY: 0, hasBones: true, ground: true });
		expect(mountProps(target)).toEqual(props(-4, 0, [1, 2]));
		applyMountProps(target, props());
		expect(target).toMatchObject({ hasOffset: false, hasBones: false });
	});
});

describe("outfitFrame", () => {
	const outfit = (groups: number[], animateAlways = false) =>
		({
			props: { animateAlways },
			frameGroups: groups.map((frames, type) => ({
				type,
				frames,
				durations: Array.from({ length: frames }, () => ({ min: 100, max: 100 })),
			})),
		}) as unknown as Thing;

	it("stands still on frame 0 with a single group", () => {
		expect(outfitFrame(outfit([3]), 5000, { walking: false, improved: false })).toEqual({ group: 0, frame: 0 });
	});

	it("skips the standing frame while an old outfit walks", () => {
		const seen = new Set<number>();
		for (let time = 0; time < 3000; time += 10)
			seen.add(outfitFrame(outfit([3]), time, { walking: true, improved: false }).frame);
		expect([...seen].sort()).toEqual([1, 2]);
	});

	it("uses the walking group, and the durations of the idle one", () => {
		expect(outfitFrame(outfit([2, 8]), 0, { walking: true, improved: true }).group).toBe(1);
		expect(outfitFrame(outfit([2, 8]), 150, { walking: false, improved: true })).toEqual({ group: 0, frame: 1 });
	});
});

describe("placeImages", () => {
	it("draws in order and cuts what is outside", () => {
		const solid = (red: number) => {
			const image = new ImageData(2, 2);
			for (let i = 0; i < 16; i += 4) image.data.set([red, 0, 0, 255], i);
			return image;
		};
		const out = placeImages(
			[
				{ image: solid(1), x: -1, y: -1 },
				{ image: solid(2), x: 1, y: 1 },
				{ image: solid(3), x: 90000, y: 0 },
			],
			2,
			2,
		);
		expect([0, 1, 2, 3].map((i) => out.data[i * 4])).toEqual([1, 0, 0, 2]);
	});
});
