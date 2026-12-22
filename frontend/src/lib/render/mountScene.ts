// Where clients draw a mount and its rider, from the offset and bones flags.
// Ports Outfit::draw and ThingType::draw of AstraClient and OTClient/OTCv8.
import type { FrameGroup, Thing } from "../api";
import { frameGroupAt } from "../thing";
import { clamp } from "../util/math";
import { previewDurations } from "./animator";
import { blendOver } from "./compose";

/**
 * astra: a negative offset moves the mount once and leaves the rider alone,
 * positive ones work like in otclient.
 * otclient: the offset of the mount moves the mount twice and the rider once.
 * dll: the Tibia 8.60 client with the Baiak Black DLL. Negative offsets as in
 * astra; positive ones move the mount and the rider once, and there are no bones.
 */
export type MountClient = "astra" | "otclient" | "dll";

/** Clients where a rider keeps its own offset once an offset is negative. */
export const splitsNegative = (client: MountClient): boolean => client !== "otclient";

export type Vec = [number, number];

/** The properties the mount window edits. */
export interface MountProps {
	offsetX: number;
	offsetY: number;
	hasBones: boolean;
	/** By direction: north, east, south, west. */
	bones: { x: number; y: number }[];
}

/** Offsets are stored for 32 px tiles, whatever the size of the sprites. */
const TILE = 32;

export function mountProps(props: Thing["props"]): MountProps {
	return {
		offsetX: props.hasOffset ? props.offsetX : 0,
		offsetY: props.hasOffset ? props.offsetY : 0,
		hasBones: props.hasBones,
		bones: [0, 1, 2, 3].map((direction) => ({
			x: props.bones?.[direction]?.x ?? 0,
			y: props.bones?.[direction]?.y ?? 0,
		})),
	};
}

export function sameMountProps(left: MountProps, right: MountProps): boolean {
	return JSON.stringify(left) === JSON.stringify(right);
}

/** Writes the edited properties into those of a thing. Bones turned off keep nothing. */
export function applyMountProps(props: Thing["props"], edited: MountProps): void {
	props.hasOffset = edited.offsetX !== 0 || edited.offsetY !== 0;
	props.offsetX = edited.offsetX;
	props.offsetY = edited.offsetY;
	props.hasBones = edited.hasBones;
	props.bones = edited.bones.map((bone) => (edited.hasBones ? { ...bone } : { x: 0, y: 0 })) as typeof props.bones;
}

/**
 * An offset or bone after an edit, within min and max. A stored axis outside
 * of them stays until it is edited itself.
 */
export function editedPoint(stored: { x: number; y: number }, x: number, y: number, min: number, max: number) {
	const axis = (value: number, before: number) => (value === before ? before : clamp(value, min, max) || 0);
	return { x: axis(x, stored.x), y: axis(y, stored.y) };
}

export const isNegative = (props: MountProps): boolean => props.offsetX < 0 || props.offsetY < 0;

/** Clients read bones unsigned: -1 becomes 65535 and the mount is drawn far off the screen. */
const unsigned = (value: number) => value & 0xffff;

export function hasNegativeBones(props: MountProps): boolean {
	return props.hasBones && props.bones.some((bone) => bone.x < 0 || bone.y < 0);
}

export interface Placement {
	mount: MountProps;
	rider: MountProps;
	mountWidth: number;
	riderWidth: number;
	direction: number;
	client: MountClient;
}

/** How far the bones move the mount; they need the flag on both outfits. */
export function boneShift({ mount, rider, mountWidth, riderWidth, direction, client }: Placement): Vec {
	if (client === "dll" || !mount.hasBones || !rider.hasBones) return [0, 0];
	const bonus = Math.abs(mountWidth - riderWidth) * TILE;
	const from = rider.bones[direction];
	const to = mount.bones[direction];
	return [unsigned(from.x) - unsigned(to.x) + bonus, unsigned(from.y) - unsigned(to.y) + bonus];
}

const minus = (value: number) => (value === 0 ? 0 : -value);

/** Pixels (of 32 px tiles) the mount and the rider are drawn away from the tile of the creature. */
export function placeMounted(input: Placement): { mount: Vec; rider: Vec } {
	const { mount, rider, client } = input;
	const [boneX, boneY] = boneShift(input);
	const once = client === "dll" || (client === "astra" && isNegative(mount));
	const times = once ? 1 : 2;
	const riderOwn = splitsNegative(client) && (isNegative(mount) || isNegative(rider));
	const riderBy = riderOwn ? rider : mount;
	return {
		mount: [boneX - times * mount.offsetX, boneY - times * mount.offsetY],
		rider: [minus(riderBy.offsetX), minus(riderBy.offsetY)],
	};
}

/** The offset of the mount that draws it at (or, moving it twice, next to) a place. */
export function offsetForMountAt(target: Vec, input: Placement): Vec {
	const [boneX, boneY] = boneShift(input);
	const once: Vec = [minus(target[0] - boneX), minus(target[1] - boneY)];
	if (input.client === "dll" || (input.client === "astra" && (once[0] < 0 || once[1] < 0))) return once;
	return [Math.round(once[0] / 2) || 0, Math.round(once[1] / 2) || 0];
}

export interface FrameContext {
	walking: boolean;
	improved: boolean;
}

/** The frame group and frame an outfit shows at a time, standing or walking. */
export function outfitFrame(
	thing: Thing,
	time: number,
	{ walking, improved }: FrameContext,
): { group: number; frame: number } {
	const groups = thing.frameGroups.length;
	const group = walking && groups > 1 ? 1 : 0;
	const frames = frameGroupAt(thing, group);
	const animateAlways = !!thing.props.animateAlways;
	if (!frames || frames.frames < 2 || !(walking || groups > 1 || animateAlways)) return { group, frame: 0 };
	const durations = previewDurations(frames, { outfit: true, groups, animateAlways, improved });
	const total = durations.reduce((sum, duration) => sum + duration.min, 0);
	let left = total > 0 ? time % total : 0;
	for (let frame = 0; frame < durations.length; frame++) {
		if (left < durations[frame].min) return { group, frame };
		left -= durations[frame].min;
	}
	return { group, frame: 0 };
}

/** Tiles around the tile of the creature the scene shows. */
export interface SceneTiles {
	columns: number;
	rows: number;
	/** The tile of the creature. */
	x: number;
	y: number;
}

export function sceneTiles(groups: (FrameGroup | null)[]): SceneTiles {
	const width = Math.max(1, ...groups.map((group) => group?.width ?? 1));
	const height = Math.max(1, ...groups.map((group) => group?.height ?? 1));
	return { columns: width + 2, rows: height + 2, x: width, y: height };
}

/** Draws images over each other at their places, cut at the edges. */
export function placeImages(
	images: { image: ImageData; x: number; y: number }[],
	width: number,
	height: number,
): ImageData {
	const out = new ImageData(width, height);
	for (const { image, x, y } of images) {
		const fromX = Math.max(0, -x);
		const toX = Math.min(image.width, width - x);
		for (let row = Math.max(0, -y); row < Math.min(image.height, height - y); row++)
			for (let column = fromX; column < toX; column++)
				blendOver(out.data, ((y + row) * width + x + column) * 4, image.data, (row * image.width + column) * 4);
	}
	return out;
}
