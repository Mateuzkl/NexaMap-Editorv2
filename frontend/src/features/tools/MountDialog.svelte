<script lang="ts" module>
	import type { MountClient } from "../../lib/render/mountScene";

	// Kept while the app runs, to go on where the window was closed.
	let savedMount = 0;
	let savedRider = 0;
	let savedClient: MountClient = "astra";
</script>

<script lang="ts">
	import { onMount } from "svelte";
	import { Category, errorMessage, normalizeThing, res, ThingService, type Thing } from "../../lib/api";
	import {
		applyMountProps,
		boneShift,
		hasNegativeBones,
		isNegative,
		mountProps,
		editedPoint,
		offsetForMountAt,
		placeMounted,
		sameMountProps,
		splitsNegative,
		type MountProps,
		type Placement,
		type Vec,
	} from "../../lib/render/mountScene";
	import { PALETTE_SIZE, type OutfitColors } from "../../lib/render/outfit";
	import { app, run, toast, versions } from "../../lib/state/app.svelte";
	import { ask } from "../../lib/confirm.svelte";
	import { hasImprovedAnimations } from "../../lib/thing";
	import Dialog from "../../lib/ui/Dialog.svelte";
	import Icon from "../../lib/ui/Icon.svelte";
	import { loading as imgLoading } from "../../lib/ui/loading";
	import NumberField from "../../lib/ui/NumberField.svelte";
	import Select from "../../lib/ui/Select.svelte";
	import VirtualGrid from "../../lib/ui/VirtualGrid.svelte";
	import { toCss } from "../../lib/pixelscale";
	import MountScene from "./MountScene.svelte";

	const DIRECTIONS = ["North", "East", "South", "West"];
	const GALLERY = 5;
	const STAGE_WIDTH = 620;
	const STAGE_HEIGHT = 386;
	const OFFSET_LIMIT = 1000;
	const TICK_MS = 40;

	type Target = "offset" | "bones" | "rider";
	interface Rider {
		id: number;
		colors: OutfitColors;
	}

	let lists = $state.raw<{ mounts: number[]; riders: number[] }>({ mounts: [], riders: [] });
	let listed = $state(false);
	let list = $state<"mounts" | "riders">("mounts");
	let jump = $state("");
	let scrollTo = $state<number | null>(null);

	let mountId = $state(savedMount);
	let main = $state<Rider>({ id: savedRider, colors: randomColors() });
	let gallery = $state<Rider[]>([]);
	let things = $state.raw(new Map<number, Thing>());
	/** Edited properties by outfit; what equals the saved ones is not a change. */
	let edits = $state<Record<number, MountProps>>({});

	let direction = $state(2);
	let client = $state<MountClient>(savedClient);
	let target = $state<Target>("offset");
	let walking = $state(false);
	let addons = $state(false);
	let playing = $state(true);
	let time = $state(0);
	let zoom = $state(1);

	const improved = $derived(hasImprovedAnimations(app.project?.info));
	const bonesSupported = $derived(app.supported.has("hasBones"));
	const mount = $derived(things.get(mountId) ?? null);
	const rider = $derived(things.get(main.id) ?? null);
	const mountEdit = $derived(editOf(mountId));
	const riderEdit = $derived(editOf(main.id));
	const changed = $derived(
		Object.keys(edits)
			.map(Number)
			.filter((id) => things.has(id) && !sameMountProps(edits[id], mountProps(things.get(id)!.props))),
	);
	const placement = $derived<Placement | null>(
		mount && rider && mountEdit && riderEdit
			? {
					mount: mountEdit,
					rider: riderEdit,
					mountWidth: mount.frameGroups[0]?.width ?? 1,
					riderWidth: rider.frameGroups[0]?.width ?? 1,
					direction,
					client,
				}
			: null,
	);
	const bonesWork = $derived(!!mountEdit?.hasBones && !!riderEdit?.hasBones);
	const riderOffsetWorks = $derived(
		splitsNegative(client) && !!mountEdit && !!riderEdit && (isNegative(mountEdit) || isNegative(riderEdit)),
	);

	function editOf(id: number): MountProps | null {
		const thing = things.get(id);
		return edits[id] ?? (thing ? mountProps(thing.props) : null);
	}

	function randomColors(): OutfitColors {
		const color = () => Math.floor(Math.random() * PALETTE_SIZE);
		return { head: color(), body: color(), legs: color(), feet: color() };
	}

	function randomRider(): Rider {
		const { riders } = lists;
		return { id: riders[Math.floor(Math.random() * riders.length)] ?? 0, colors: randomColors() };
	}

	function shuffle() {
		if (lists.riders.length) gallery = Array.from({ length: GALLERY }, randomRider);
	}

	onMount(() => {
		void load();
		const timer = setInterval(() => playing && (time += TICK_MS), TICK_MS);
		return () => clearInterval(timer);
	});

	async function load() {
		try {
			const found = await ThingService.MountLists();
			lists = { mounts: found.mounts ?? [], riders: found.riders ?? [] };
		} catch (err) {
			toast(errorMessage(err), "error");
			return;
		} finally {
			listed = true;
		}
		const focused = app.category === Category.CategoryOutfit ? app.focused : null;
		if (focused && lists.riders.includes(focused)) main.id = focused;
		else if (focused) mountId = focused;
		if (!lists.riders.includes(main.id)) main.id = lists.riders[0] ?? 0;
		if (mountId < 1 || mountId > app.maxId(Category.CategoryOutfit)) mountId = lists.mounts[0] ?? 0;
		scrollTo = Math.max(0, lists.mounts.indexOf(mountId));
		shuffle();
	}

	// The outfits shown, loaded again when the client changes (undo, saving).
	let thingsRev = -1;
	$effect(() => {
		const rev = app.rev;
		const wanted = [mountId, main.id, ...gallery.map((shown) => shown.id), ...Object.keys(edits).map(Number)];
		const missing = [...new Set(wanted)].filter((id) => id > 0 && (rev !== thingsRev || !things.has(id)));
		if (!missing.length) return;
		let stale = false;
		Promise.all(missing.map((id) => ThingService.Get(Category.CategoryOutfit, id))).then(
			(got) => {
				if (stale) return;
				const next = rev === thingsRev ? new Map(things) : new Map<number, Thing>();
				for (const thing of got) if (thing) next.set(thing.id, normalizeThing(thing));
				thingsRev = rev;
				things = next;
			},
			(err) => !stale && toast(errorMessage(err), "error"),
		);
		return () => (stale = true);
	});

	$effect(() => {
		savedMount = mountId;
		savedRider = main.id;
		savedClient = client;
	});

	function edit(id: number, change: (props: MountProps) => void) {
		const current = editOf(id);
		if (!current) return;
		const next = $state.snapshot(current) as MountProps;
		change(next);
		edits[id] = next;
	}

	function setOffset(id: number, x: number, y: number) {
		edit(id, (props) => {
			const stored = { x: props.offsetX, y: props.offsetY };
			({ x: props.offsetX, y: props.offsetY } = editedPoint(stored, x, y, -OFFSET_LIMIT, OFFSET_LIMIT));
		});
	}

	function setBone(id: number, x: number, y: number) {
		edit(id, (props) => {
			// Clients read bones unsigned.
			props.bones[direction] = editedPoint(props.bones[direction], x, y, 0, OFFSET_LIMIT);
		});
	}

	function bonesEverywhere(id: number) {
		edit(id, (props) => {
			props.bones = props.bones.map(() => ({ ...props.bones[direction] }));
		});
	}

	function setHasBones(id: number, on: boolean) {
		edit(id, (props) => (props.hasBones = on));
	}

	/** Moves what is being adjusted by screen pixels, from where it was at `from`. */
	function moveFrom(from: Placement, dx: number, dy: number) {
		if (target === "offset") {
			const [x, y] = placeMounted(from).mount;
			const [offsetX, offsetY] = offsetForMountAt([x + dx, y + dy], from);
			setOffset(mountId, offsetX, offsetY);
		} else if (target === "bones") {
			const bone = from.mount.bones[direction];
			if (from.mount.hasBones) setBone(mountId, bone.x - dx, bone.y - dy);
		} else setOffset(main.id, from.rider.offsetX - dx, from.rider.offsetY - dy);
	}

	let drag: { pointer: number; x: number; y: number; from: Placement } | null = null;
	let dragging = $state(false);

	function dragStart(event: PointerEvent) {
		if (event.button !== 0 || !placement) return;
		(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
		drag = {
			pointer: event.pointerId,
			x: event.clientX,
			y: event.clientY,
			from: $state.snapshot(placement) as Placement,
		};
		dragging = true;
	}

	function dragMove(event: PointerEvent) {
		if (drag?.pointer !== event.pointerId) return;
		const delta = (now: number, start: number) => Math.round(toCss(now - start) / zoom);
		moveFrom(drag.from, delta(event.clientX, drag.x), delta(event.clientY, drag.y));
	}

	function dragEnd() {
		drag = null;
		dragging = false;
	}

	const ARROWS: Record<string, Vec> = { ArrowUp: [0, -1], ArrowRight: [1, 0], ArrowDown: [0, 1], ArrowLeft: [-1, 0] };

	function onStageKey(event: KeyboardEvent) {
		const arrow = ARROWS[event.key];
		if (!arrow || !mountEdit || !riderEdit) return;
		event.preventDefault();
		const by = event.shiftKey ? 10 : 1;
		// Keys change the stored value by one, so every value can be reached.
		if (target === "bones") {
			const bone = mountEdit.bones[direction];
			if (mountEdit.hasBones) setBone(mountId, bone.x - arrow[0] * by, bone.y - arrow[1] * by);
			return;
		}
		const [id, props] = target === "offset" ? [mountId, mountEdit] : [main.id, riderEdit];
		setOffset(id, props.offsetX - arrow[0] * by, props.offsetY - arrow[1] * by);
	}

	function pick(id: number) {
		if (list === "mounts") mountId = id;
		else main = { id, colors: main.colors };
	}

	function onJump(event: KeyboardEvent) {
		if (event.key !== "Enter") return;
		const id = parseInt(jump, 10);
		if (!(id >= 1 && id <= app.maxId(Category.CategoryOutfit))) return;
		if (list === "riders" && !lists.riders.includes(id)) {
			toast(`Outfit #${id} has no mounted pattern, so it cannot ride.`);
			return;
		}
		// A mount can be any outfit, also one the list leaves out.
		pick(id);
		const index = lists[list].indexOf(id);
		if (index >= 0) scrollTo = index;
	}

	function reset(ids: number[]) {
		for (const id of ids) delete edits[id];
	}

	async function save() {
		if (!changed.length) return;
		if (app.dirty) {
			toast("Apply or revert the object changes first.");
			return;
		}
		const ids = [...changed];
		// The edits can change or be reset while this saves.
		const applied = $state.snapshot(edits);
		const saved = await run("Saving offsets", async () => {
			const fresh = await Promise.all(ids.map((id) => ThingService.Get(Category.CategoryOutfit, id)));
			const updated = fresh.filter((thing) => !!thing).map(normalizeThing);
			for (const thing of updated) applyMountProps(thing.props, applied[thing.id]);
			await ThingService.UpdateMany(updated);
			// Drop the saved edits, or undoing in the client would show them as changes.
			const next = new Map(things);
			for (const thing of updated) next.set(thing.id, thing);
			things = next;
			reset(ids.filter((id) => edits[id] && sameMountProps(edits[id], applied[id])));
			return true;
		});
		if (!saved) return;
		toast(
			`Changed ${ids.length === 1 ? `outfit #${ids[0]}` : `${ids.length} outfits`}. Save the client to write the files; Ctrl+Z undoes it.`,
			"success",
		);
	}

	async function close() {
		if (
			changed.length &&
			!(await ask({
				title: "Discard changes?",
				message: `The offsets of ${changed.map((id) => `#${id}`).join(", ")} are not applied.`,
				ok: "Discard",
				danger: true,
			}))
		)
			return;
		app.dialog = null;
	}
</script>

{#snippet offsetFields(id: number, props: MountProps)}
	<div class="row">
		<NumberField
			label="X"
			value={props.offsetX}
			min={-OFFSET_LIMIT}
			max={OFFSET_LIMIT}
			onchange={(value) => setOffset(id, value, props.offsetY)}
		/>
		<NumberField
			label="Y"
			value={props.offsetY}
			min={-OFFSET_LIMIT}
			max={OFFSET_LIMIT}
			onchange={(value) => setOffset(id, props.offsetX, value)}
		/>
		<button class="t-btn" title="Set the offset to 0, 0" onclick={() => setOffset(id, 0, 0)}>Zero</button>
	</div>
{/snippet}

{#snippet boneFields(id: number, props: MountProps, label: string)}
	<label class="row check"
		><input
			class="t-check"
			type="checkbox"
			checked={props.hasBones}
			disabled={!bonesSupported && !props.hasBones}
			onchange={(event) => setHasBones(id, event.currentTarget.checked)}
		/>{label} #{id} has bones</label
	>
	{#if props.hasBones}
		<div class="row">
			<NumberField
				label="X"
				value={props.bones[direction].x}
				min={0}
				max={OFFSET_LIMIT}
				onchange={(value) => setBone(id, value, props.bones[direction].y)}
			/>
			<NumberField
				label="Y"
				value={props.bones[direction].y}
				min={0}
				max={OFFSET_LIMIT}
				onchange={(value) => setBone(id, props.bones[direction].x, value)}
			/>
			<button
				class="t-btn"
				title="Use the bones of this direction for all four"
				onclick={() => bonesEverywhere(id)}>To all</button
			>
		</div>
		{#if hasNegativeBones(props)}
			<p class="warn">Negative bones: clients read them unsigned and draw the mount off the screen.</p>
		{/if}
	{/if}
{/snippet}

<Dialog title="Mount Offsets" width={1120} onclose={close}>
	<div class="body">
		<div class="side col">
			<div class="t-tabs">
				<button
					class="t-tab"
					class:on={list === "mounts"}
					title="Outfits that could be a mount. Clients do not mark mounts, so monsters are listed too."
					onclick={() => (list = "mounts")}>Mounts</button
				>
				<button
					class="t-tab"
					class:on={list === "riders"}
					title="Outfits with a mounted pattern"
					onclick={() => (list = "riders")}>Outfits</button
				>
			</div>
			<input class="t-input" placeholder="Go to id… (Enter)" bind:value={jump} onkeydown={onJump} />
			<div class="t-panel grid">
				{#if listed && !lists[list].length}
					<p class="t-label none">
						{list === "mounts" ? "No outfit that could be a mount." : "No outfit with a mounted pattern."}
					</p>
				{/if}
				{#key list}
					<VirtualGrid count={lists[list].length} cellWidth={62} cellHeight={78} gap={2} {scrollTo}>
						{#snippet cell(i)}
							{@const id = lists[list][i]}
							{@const src = res.thumb(
								Category.CategoryOutfit,
								id,
								versions.thing(Category.CategoryOutfit, id),
							)}
							<button
								class="cell"
								class:sel={id === (list === "mounts" ? mountId : main.id)}
								title="#{id}"
								onclick={() => pick(id)}
							>
								<span class="thumb"
									><img
										class="pixel"
										{src}
										alt=""
										loading="lazy"
										draggable="false"
										use:imgLoading={src}
									/></span
								>
								<span class="id" class:edited={changed.includes(id)}
									>{id}{changed.includes(id) ? " *" : ""}</span
								>
							</button>
						{/snippet}
					</VirtualGrid>
				{/key}
			</div>
		</div>

		<div class="center col">
			<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
			<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
			<div
				class="stage"
				class:dragging
				style="height:{STAGE_HEIGHT}px"
				tabindex="0"
				role="application"
				aria-label="Mount preview. Drag or use the arrow keys to move."
				title="Drag to move. Arrow keys: 1 px, with Shift 10 px. The green tile is where the creature stands."
				onpointerdown={dragStart}
				onpointermove={dragMove}
				onpointerup={dragEnd}
				onpointercancel={dragEnd}
				onkeydown={onStageKey}
			>
				<MountScene
					{mount}
					{mountEdit}
					{rider}
					{riderEdit}
					{direction}
					{client}
					{walking}
					{improved}
					{time}
					{addons}
					colors={main.colors}
					maxWidth={STAGE_WIDTH}
					maxHeight={STAGE_HEIGHT}
					bind:zoom
				/>
			</div>
			<div class="row controls">
				{#each ["arrowN", "arrowE", "arrowS", "arrowW"] as icon, d}
					<button
						class="t-icon-btn"
						class:on={direction === d}
						title={DIRECTIONS[d]}
						onclick={() => (direction = d)}><Icon name={icon} /></button
					>
				{/each}
				<span class="t-vsep"></span>
				<button
					class="t-icon-btn"
					class:on={playing}
					title={playing ? "Pause" : "Play"}
					onclick={() => (playing = !playing)}><Icon name={playing ? "pause" : "play"} /></button
				>
				<label class="row check"><input class="t-check" type="checkbox" bind:checked={walking} />Walking</label>
				<label class="row check"><input class="t-check" type="checkbox" bind:checked={addons} />Addons</label>
				<span class="grow"></span>
				<button
					class="t-btn"
					title="Another random outfit and colors on the mount"
					disabled={!lists.riders.length}
					onclick={() => (main = randomRider())}>Random outfit</button
				>
			</div>
			<div class="row">
				<span class="t-label">Same mount, other outfits (click one to use it)</span>
				<span class="grow"></span>
				<button class="t-btn" disabled={!lists.riders.length} onclick={shuffle}>Shuffle</button>
			</div>
			<div class="gallery">
				{#each gallery as shown, i (i)}
					<button
						class="tryout"
						title="Outfit #{shown.id}"
						onclick={() => (main = { id: shown.id, colors: { ...shown.colors } })}
					>
						<MountScene
							{mount}
							{mountEdit}
							rider={things.get(shown.id) ?? null}
							riderEdit={editOf(shown.id)}
							{direction}
							{client}
							{walking}
							{improved}
							{time}
							{addons}
							colors={shown.colors}
							maxWidth={140}
							maxHeight={140}
						/>
						<span class="id">{shown.id}</span>
					</button>
				{/each}
			</div>
		</div>

		<div class="side col">
			<span class="t-label">Draw like</span>
			<Select
				width={210}
				value={client}
				options={[
					{ value: "astra" as MountClient, label: "AstraClient" },
					{ value: "otclient" as MountClient, label: "OTClient / OTCv8" },
					{ value: "dll" as MountClient, label: "Tibia 8.60 + Baiak DLL" },
				]}
				title="Clients place mounts differently: choose the one your players use"
				onchange={(value) => (client = value)}
			/>
			<span class="t-label">Dragging moves</span>
			<div class="t-tabs">
				<button class="t-tab" class:on={target === "offset"} onclick={() => (target = "offset")}>Mount</button>
				<button class="t-tab" class:on={target === "bones"} onclick={() => (target = "bones")}>Bones</button>
				<button class="t-tab" class:on={target === "rider"} onclick={() => (target = "rider")}>Outfit</button>
			</div>

			{#if mountEdit && riderEdit}
				{#if target === "offset"}
					<span class="t-value">Offset of mount #{mountId}</span>
					{@render offsetFields(mountId, mountEdit)}
					<p class="t-label note">One value for the four directions.</p>
					{#if client === "dll"}
						<p class="t-label note">
							{isNegative(mountEdit)
								? "X or Y is negative: only the mount moves."
								: "Neither X nor Y is negative: the mount and the outfit move together. Only a negative value moves the mount against the outfit."}
						</p>
					{:else if client === "astra"}
						<p class="t-label note">
							{isNegative(mountEdit)
								? "X or Y is negative: only the mount moves, one pixel per unit."
								: "Neither X nor Y is negative: the mount moves two pixels per unit and takes the outfit along by one."}
						</p>
					{:else}
						<p class="t-label note">
							The mount moves two pixels per unit and takes the outfit along by one.
						</p>
						{#if isNegative(mountEdit)}
							<p class="warn">
								Negative offsets need a client with the GameNegativeOffset feature. Older ones draw the
								mount off the screen.
							</p>
						{/if}
					{/if}
				{:else if target === "bones"}
					<span class="t-value">Bones facing {DIRECTIONS[direction].toLowerCase()}</span>
					{@render boneFields(mountId, mountEdit, "Mount")}
					{@render boneFields(main.id, riderEdit, "Outfit")}
					{#if !bonesSupported}
						<p class="warn">This client version does not store bones.</p>
					{:else if client === "dll"}
						<p class="warn">The DLL ignores bones. Use the offset.</p>
					{:else if !bonesWork}
						<p class="warn">Bones only work when both the mount and the outfit have them.</p>
					{:else if placement}
						{@const shift = boneShift(placement)}
						<p class="t-label note">
							They move the mount by {shift[0]}, {shift[1]} (outfit less mount{placement.mountWidth !==
							placement.riderWidth
								? ", plus 32 per tile of width between them"
								: ""}).
						</p>
					{/if}
				{:else}
					<span class="t-value">Offset of outfit #{main.id}</span>
					{@render offsetFields(main.id, riderEdit)}
					<p class="t-label note">It also moves the outfit without a mount.</p>
					{#if !riderOffsetWorks}
						<p class="warn">
							Nothing moves here: {splitsNegative(client) ? "with positive offsets" : "in this client"} a mounted
							outfit follows the offset of the mount.
						</p>
					{/if}
				{/if}
			{:else}
				<p class="t-label note">Choose a mount and an outfit.</p>
			{/if}

			<span class="grow"></span>
			<button
				class="t-btn"
				disabled={!changed.includes(mountId) && !changed.includes(main.id)}
				title="Back to the stored values of the shown mount and outfit"
				onclick={() => reset([mountId, main.id])}>Reset shown</button
			>
		</div>
	</div>

	{#snippet footer()}
		<span class="t-label status"
			>{changed.length ? `Not applied: ${changed.map((id) => `#${id}`).join(", ")}` : "No changes"}</span
		>
		<span class="grow"></span>
		<button class="t-btn primary" disabled={!changed.length || !!app.busy} onclick={save}>Apply</button>
		<button class="t-btn" onclick={close}>Close</button>
	{/snippet}
</Dialog>

<style>
	.body {
		display: flex;
		gap: 10px;
		height: 590px;
	}
	.col {
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.side {
		width: 216px;
		flex: none;
	}
	.center {
		flex: 1;
		min-width: 0;
	}
	.grid {
		position: relative;
		flex: 1;
		min-height: 0;
		display: flex;
		padding: 3px;
	}
	.none {
		position: absolute;
		inset: 12px;
		white-space: normal;
	}
	.cell {
		width: 62px;
		height: 78px;
		padding: 1px;
		border: 1px solid transparent;
		background: none;
		display: flex;
		flex-direction: column;
		align-items: center;
		font: inherit;
		color: var(--text-dim);
		cursor: pointer;
	}
	.cell:hover {
		background: rgba(255, 255, 255, 0.05);
	}
	.cell.sel {
		background: var(--select);
		color: var(--text-bright);
	}
	.thumb {
		width: 58px;
		height: 60px;
		display: grid;
		place-items: center;
	}
	.thumb img {
		max-width: 58px;
		max-height: 60px;
		object-fit: contain;
	}
	.id {
		font: var(--fs-small) / 13px var(--font-small);
	}
	.id.edited {
		color: var(--gold);
	}
	.stage {
		flex: none;
		display: grid;
		place-items: center;
		overflow: hidden;
		background: #3a3a3a;
		border: 1px solid #111;
		cursor: grab;
		touch-action: none;
		user-select: none;
	}
	.stage:focus-visible {
		outline: 1px solid var(--gold);
	}
	.stage.dragging {
		cursor: grabbing;
	}
	.check {
		gap: 4px;
		cursor: pointer;
		white-space: nowrap;
	}
	.gallery {
		flex: 1;
		min-height: 0;
		display: grid;
		grid-template-columns: repeat(5, 1fr);
		gap: 4px;
		align-content: start;
	}
	.tryout {
		position: relative;
		height: 140px;
		padding: 0;
		overflow: hidden;
		background: #3a3a3a;
		border: 1px solid #111;
		cursor: pointer;
	}
	/* Centered also when it is larger than the box. */
	.tryout :global(.scene) {
		position: absolute;
		left: 50%;
		top: 50%;
		transform: translate(-50%, -50%);
	}
	.tryout:hover {
		border-color: var(--gold);
	}
	.tryout .id {
		position: absolute;
		left: 3px;
		bottom: 1px;
		color: #fff;
		text-shadow: 1px 1px 0 #000;
	}
	.note,
	.warn {
		margin: 0;
		white-space: normal;
		line-height: 1.35;
	}
	.warn {
		color: var(--gold);
	}
	.status {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
</style>
