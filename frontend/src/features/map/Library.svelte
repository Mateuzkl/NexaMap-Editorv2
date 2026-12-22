<script lang="ts">
	import { tick, untrack } from "svelte";
	import { errorMessage } from "../../lib/api";
	import { ask, askText } from "../../lib/confirm.svelte";
	import { openContextMenu } from "../../lib/menu.svelte";
	import { app, toast } from "../../lib/state/app.svelte";
	import { readJson, saveJson } from "../../lib/state/storage";
	import { MapService, SpawnFormat, type CreatureType, type PaletteBrush } from "../../lib/map/data/api";
	import { ITEM_KIND, TOP_ORDER } from "../../lib/map/data/items";
	import { mapCommands } from "../../lib/map/view/commands";
	import {
		creatureOutfit,
		isBrushActive,
		isFavoriteBrush,
		loadMapData,
		map,
		namedBrush,
		reloadPalette,
		selectBrush,
		toggleFavoriteBrush,
		type BrushSel,
	} from "../../lib/map/state.svelte";
	import Icon from "../../lib/ui/Icon.svelte";
	import SearchField from "../../lib/ui/SearchField.svelte";
	import Select from "../../lib/ui/Select.svelte";
	import Slider from "../../lib/ui/Slider.svelte";
	import { fitCells } from "../../lib/ui/gridFit";
	import VirtualRows from "../../lib/ui/VirtualRows.svelte";
	import VirtualGrid from "../../lib/ui/VirtualGrid.svelte";
	import BrushPreview from "./BrushPreview.svelte";
	import ItemIcon from "./ItemIcon.svelte";
	import SuggestStrip from "./SuggestStrip.svelte";

	type View = "terrain" | "decor" | "items" | "creatures";
	const VIEWS: { id: View; label: string; title: string }[] = [
		{ id: "terrain", label: "Terrain", title: "Grounds, walls, carpets and tables: they join their neighbors" },
		{ id: "decor", label: "Decor", title: "Doodads: trees, stones, furniture, scattered by the brush" },
		{ id: "items", label: "Items", title: "Every item of the client, placed as is" },
		{ id: "creatures", label: "Creatures", title: "Monsters and NPCs" },
	];
	type ItemKind = "all" | "ground" | "wall" | "door" | "stair" | "border" | "container" | "pickup" | "other";
	const ITEM_KINDS: { id: ItemKind; label: string; title: string }[] = [
		{ id: "all", label: "All", title: "All items" },
		{ id: "ground", label: "Ground", title: "Ground tiles" },
		{ id: "wall", label: "Walls", title: "Walls and bottom architectural items" },
		{ id: "door", label: "Doors", title: "Doors" },
		{ id: "stair", label: "Stairs", title: "Stairs, ramps, holes and teleports" },
		{ id: "border", label: "Borders", title: "Borders and ground edges" },
		{ id: "container", label: "Boxes", title: "Containers and depots" },
		{ id: "pickup", label: "Loot", title: "Items players can pick up" },
		{ id: "other", label: "Other", title: "Everything else: decoration, furniture, top items" },
	];
	const TERRAIN_GROUPS: { kinds: string[]; label: string }[] = [
		{ kinds: ["ground"], label: "Grounds" },
		{ kinds: ["wall", "decoration"], label: "Walls" },
		{ kinds: ["carpet"], label: "Carpets" },
		{ kinds: ["table"], label: "Tables" },
	];

	/** How a tab shows its entries: rows with names, or a grid of icons. */
	type Layout = "list" | "grid";
	// Brushes and creatures are told apart by name, raw items by their look.
	const DEFAULT_LAYOUTS: Record<View, Layout> = { terrain: "list", decor: "list", items: "grid", creatures: "list" };
	/** How many times the grid icons are enlarged: whole multiples keep the pixels sharp. */
	const MAX_ZOOM = 4;

	// Everything loadPrefs reads is declared above it.
	const PREFS_KEY = "map:library";
	const prefs = loadPrefs();
	let view = $state<View>(prefs.view);
	let collectionsByView = $state<Record<View, string>>(prefs.collectionsByView);
	let layouts = $state<Record<View, Layout>>(prefs.layouts);
	const layout = $derived(layouts[view]);
	let zoom = $state(prefs.zoom);
	/** The smallest grid cell: the 34px slot enlarged, with its 1px border. Cells grow to fill the width. */
	const cellSize = $derived(34 * zoom + 2);
	// The brush and creature grids fit their cells to the width like VirtualGrid with fill.
	let cellsWidth = $state(0);
	const cellsFit = $derived(fitCells(cellsWidth, cellSize, 2));
	let itemKind = $state<ItemKind>("all");
	let who = $state<"all" | "monster" | "npc">("all");
	let query = $state("");

	function loadPrefs(): {
		view: View;
		collectionsByView: Record<View, string>;
		layouts: Record<View, Layout>;
		zoom: number;
	} {
		const stored = (readJson(PREFS_KEY) ?? {}) as {
			view?: View;
			collection?: unknown;
			collectionsByView?: unknown;
			layouts?: unknown;
			zoom?: unknown;
		};
		const layouts = { ...DEFAULT_LAYOUTS };
		if (stored.layouts && typeof stored.layouts === "object") {
			for (const [tab, value] of Object.entries(stored.layouts)) {
				if (tab in layouts && (value === "list" || value === "grid")) layouts[tab as View] = value;
			}
		}
		const view: View = VIEWS.some((tab) => tab.id === stored.view) ? stored.view! : "terrain";
		const collectionsByView: Record<View, string> = { terrain: "", decor: "", items: "", creatures: "" };
		if (stored.collectionsByView && typeof stored.collectionsByView === "object") {
			for (const [tab, value] of Object.entries(stored.collectionsByView)) {
				if (tab in collectionsByView && typeof value === "string") collectionsByView[tab as View] = value;
			}
		} else if (typeof stored.collection === "string" && stored.collection) {
			collectionsByView[view] = stored.collection;
			collectionsByView.items = stored.collection;
		}
		return {
			view,
			collectionsByView,
			layouts,
			zoom:
				typeof stored.zoom === "number" && Number.isInteger(stored.zoom)
					? Math.min(Math.max(stored.zoom, 1), MAX_ZOOM)
					: 1,
		};
	}
	$effect(() =>
		saveJson(PREFS_KEY, {
			view,
			collectionsByView: $state.snapshot(collectionsByView),
			layouts: $state.snapshot(layouts),
			zoom,
		}),
	);

	// Ctrl+wheel over a grid enlarges its icons.
	function onwheel(event: WheelEvent) {
		if (!event.ctrlKey || layout !== "grid") return;
		event.preventDefault();
		zoom = Math.min(Math.max(zoom + (event.deltaY < 0 ? 1 : -1), 1), MAX_ZOOM);
	}

	function toggleLayout() {
		layouts[view] = layout === "grid" ? "list" : "grid";
	}

	const palette = $derived(map.palette);
	const loadingData = $derived(app.open && (!map.items || !map.palette));
	const sets = $derived(palette?.tilesets?.filter((tileset) => !!tileset) ?? []);
	const tabSets = $derived.by(() => {
		if (view === "terrain") return sets.filter((tileset) => (tileset.terrain?.length ?? 0) > 0);
		if (view === "decor") return sets.filter((tileset) => (tileset.doodads?.length ?? 0) > 0);
		if (view === "items")
			return sets.filter((tileset) => (tileset.items?.length ?? 0) + (tileset.raw?.length ?? 0) > 0);
		return [];
	});
	const activeCollection = $derived.by(() => {
		const chosen = collectionsByView[view] ?? "";
		if (!chosen) return "";
		return tabSets.some((tileset) => tileset.name === chosen) ? chosen : "";
	});
	const set = $derived(tabSets.find((tileset) => tileset.name === activeCollection) ?? null);
	const collections = $derived([
		{ value: "", label: "All collections" },
		...tabSets.map((tileset) => ({ value: tileset.name, label: tileset.name })),
	]);
	const allBrushes = $derived((palette?.brushes ?? []).filter((brush): brush is PaletteBrush => !!brush));
	const creatures = $derived((palette?.creatures ?? []).filter((creature): creature is CreatureType => !!creature));

	const search = $derived(query.trim().toLowerCase());
	const named = <T extends { name: string }>(list: T[]) =>
		search ? list.filter((entry) => entry.name.toLowerCase().includes(search)) : list;

	const terrainAll = $derived(
		set && view === "terrain"
			? ((set.terrain ?? []) as PaletteBrush[])
			: allBrushes.filter((brush) => brush.kind !== "doodad"),
	);
	const decorAll = $derived(
		set && view === "decor"
			? ((set.doodads ?? []) as PaletteBrush[])
			: allBrushes.filter((brush) => brush.kind === "doodad"),
	);
	const terrain = $derived(named(terrainAll));
	const decor = $derived(named(decorAll));

	const collectionItems = $derived.by<number[]>(() => {
		if (set && view === "items") return [...new Set([...(set.items ?? []), ...(set.raw ?? [])])];
		return map.items?.ids ?? [];
	});
	// Names, ids and id ranges ("100-200") match, as in the item search.
	const baseItems = $derived.by<number[]>(() => {
		if (!search || !map.items) return collectionItems;
		const hits = map.items.search(search, Infinity);
		if (!set || view !== "items") return hits;
		const hit = new Set(hits);
		return collectionItems.filter((id) => hit.has(id));
	});
	const items = $derived.by<number[]>(() => {
		const itemIndex = map.items;
		if (!itemIndex || itemKind === "all") return baseItems;
		return baseItems.filter((id) => {
			const ground = itemIndex.is(id, "ground");
			const top = itemIndex.topOf(id);
			const kind = itemIndex.kindOf(id);
			const door = kind === ITEM_KIND.door;
			const stair = itemIndex.is(id, "floorChange") || kind === ITEM_KIND.teleport;
			const border = !ground && top === TOP_ORDER.border;
			const wall = !ground && !door && top === TOP_ORDER.bottom;
			const container = itemIndex.is(id, "container") || kind === ITEM_KIND.container || kind === ITEM_KIND.depot;
			const pickup = itemIndex.is(id, "pickupable") && !container;
			switch (itemKind) {
				case "ground":
					return ground;
				case "wall":
					return wall;
				case "door":
					return door;
				case "stair":
					return stair;
				case "border":
					return border;
				case "container":
					return container;
				case "pickup":
					return pickup;
				default:
					return !ground && !wall && !door && !stair && !border && !container && !pickup;
			}
		});
	});
	/** A kind tab that lists the item (an item can be in more than one). */
	function kindOf(id: number): Exclude<ItemKind, "all"> {
		const itemIndex = map.items;
		if (!itemIndex) return "other";
		if (itemIndex.is(id, "ground")) return "ground";
		const kind = itemIndex.kindOf(id);
		if (kind === ITEM_KIND.door) return "door";
		if (itemIndex.is(id, "floorChange") || kind === ITEM_KIND.teleport) return "stair";
		const top = itemIndex.topOf(id);
		if (top === TOP_ORDER.bottom) return "wall";
		if (top === TOP_ORDER.border) return "border";
		if (itemIndex.is(id, "container") || kind === ITEM_KIND.container || kind === ITEM_KIND.depot)
			return "container";
		if (itemIndex.is(id, "pickupable")) return "pickup";
		return "other";
	}

	// An item picked from the map: open the items tab on its kind, drop the
	// filters that hide it and scroll to it while it stays the brush.
	let revealed = $state<number | null>(null);
	$effect(() => {
		const request = map.revealItem;
		if (!request) return;
		untrack(() => {
			map.revealItem = null;
			view = "items";
			itemKind = kindOf(request.id);
			if (!items.includes(request.id)) query = "";
			if (!items.includes(request.id)) collectionsByView.items = "";
			revealed = request.id;
		});
	});
	// A palette tab asked for by Window › Palette or its shortcut (T, D, R, C).
	$effect(() => {
		const tab = map.paletteTab;
		if (!tab) return;
		untrack(() => {
			map.paletteTab = null;
			view = tab;
		});
	});
	// A brush picked from the map: open its tab, drop the filters that hide
	// it and scroll to its row.
	let libraryRoot = $state<HTMLDivElement>();
	$effect(() => {
		const request = map.revealBrush;
		if (!request) return;
		untrack(() => {
			map.revealBrush = null;
			const decorBrush = request.kind === "doodad";
			view = decorBrush ? "decor" : "terrain";
			if (!(decorBrush ? decor : terrain).some((brush) => brush.name === request.name)) query = "";
			if (!(decorBrush ? decorAll : terrainAll).some((brush) => brush.name === request.name))
				collectionsByView[view] = "";
			void tick().then(() => libraryRoot?.querySelector(".m-body .on")?.scrollIntoView({ block: "nearest" }));
		});
	});

	const revealIndex = $derived.by(() => {
		if (revealed === null || map.brush?.kind !== "raw" || map.brush.item !== revealed) return null;
		const index = items.indexOf(revealed);
		return index >= 0 ? index : null;
	});
	// The item list scrolls to the item itself; the grid takes scrollTo.
	let itemRows = $state<VirtualRows<number>>();
	$effect(() => {
		const index = revealIndex;
		if (index === null || layout !== "list") return;
		void tick().then(() => itemRows?.reveal(index));
	});

	const matchedCreatures = $derived(named(creatures));
	const shownCreatures = $derived(
		matchedCreatures.filter((creature) => who === "all" || (who === "npc") === !!creature.npc),
	);
	const separate = $derived(map.active?.props.spawnFormat === SpawnFormat.SpawnsSeparate);

	const counts = $derived<Record<View, number>>({
		terrain: terrain.length,
		decor: decor.length,
		items: baseItems.length,
		creatures: matchedCreatures.length,
	});

	const brushSel = (brush: PaletteBrush): BrushSel => namedBrush(brush.name, brush.kind, brush.look);
	function itemSel(id: number): BrushSel {
		return { kind: "raw", item: id, look: id, label: map.items?.name(id) ?? `item ${id}` };
	}
	function creatureSel(creature: CreatureType): BrushSel {
		return { kind: "creature", creature: creature.name, npc: !!creature.npc, label: creature.name };
	}

	function editBrush(brush: PaletteBrush) {
		map.editBrush = { name: brush.name, type: brush.kind };
		map.dialog = "brush";
	}

	async function removeBrush(brush: PaletteBrush) {
		if (
			!(await ask({
				title: "Remove brush",
				message: `Remove the brush "${brush.name}"? Maps keep their items.`,
				ok: "Remove",
			}))
		)
			return;
		try {
			await MapService.RemoveBrush(brush.name);
			await reloadPalette();
		} catch (err) {
			toast(errorMessage(err), "error");
		}
	}

	function toggleFav(choice: BrushSel) {
		const added = toggleFavoriteBrush(choice);
		toast(added ? `Added "${choice.label}" to Favorites.` : `Removed "${choice.label}" from Favorites.`);
	}

	function brushMenu(event: MouseEvent, brush: PaletteBrush) {
		const choice = brushSel(brush);
		const favEntry = {
			label: isFavoriteBrush(choice) ? "★ Remove from favorites" : "★ Add to favorites",
			action: () => toggleFav(choice),
		};
		if (brush.builtin) {
			openContextMenu(event, [favEntry, "-", { label: "Customize brush…", action: () => editBrush(brush) }]);
			return;
		}
		openContextMenu(event, [
			favEntry,
			"-",
			{ label: "Edit brush…", action: () => editBrush(brush) },
			{ label: "Remove brush", action: () => removeBrush(brush) },
		]);
	}

	function itemMenu(event: MouseEvent, id: number) {
		const choice = itemSel(id);
		openContextMenu(event, [
			{
				label: isFavoriteBrush(choice) ? "★ Remove from favorites" : "★ Add to favorites",
				action: () => toggleFav(choice),
			},
			"-",
			{ label: "Find on the map", action: () => mapCommands.find({ ids: [id] }) },
			{ label: "Replace on the map…", action: () => mapCommands.find({ ids: [id], replace: true }) },
			"-",
			{ label: "Add to a collection…", action: () => addToCollection(id) },
			{ label: "Copy id", action: () => navigator.clipboard.writeText(String(id)) },
		]);
	}

	function creatureMenu(event: MouseEvent, creature: CreatureType) {
		const choice = creatureSel(creature);
		openContextMenu(event, [
			{
				label: isFavoriteBrush(choice) ? "★ Remove from favorites" : "★ Add to favorites",
				action: () => toggleFav(choice),
			},
		]);
	}

	async function addToCollection(id: number) {
		const name = await askText({
			title: "Add to a collection",
			label: "Collection",
			value: set && !set.auto ? set.name : "My items",
			ok: "Add",
		});
		if (!name) return;
		try {
			await MapService.AddToTileset(name, [id]);
			await reloadPalette();
			toast(`Added to ${name}.`, "success");
		} catch (err) {
			toast(errorMessage(err), "error");
		}
	}

	function newBrush() {
		map.editBrush = { name: "", type: view === "decor" ? "doodad" : "ground" };
		map.dialog = "brush";
	}
</script>

{#snippet brushRow(brush: PaletteBrush)}
	{@const choice = brushSel(brush)}
	<button
		class="m-row"
		class:on={isBrushActive(choice)}
		title="{brush.name} · double-click to edit"
		onclick={() => selectBrush(choice)}
		ondblclick={() => editBrush(brush)}
		oncontextmenu={(event) => brushMenu(event, brush)}
	>
		<span class="t-slot"><ItemIcon id={brush.look} size={24} /></span>
		<span class="m-name">{brush.name}</span>
	</button>
{/snippet}

{#snippet brushCell(brush: PaletteBrush)}
	{@const choice = brushSel(brush)}
	<button
		class="m-cell"
		class:on={isBrushActive(choice)}
		title="{brush.name} · double-click to edit"
		onclick={() => selectBrush(choice)}
		ondblclick={() => editBrush(brush)}
		oncontextmenu={(event) => brushMenu(event, brush)}
	>
		<span class="t-slot"><ItemIcon id={brush.look} size={32 * zoom} crisp /></span>
	</button>
{/snippet}

{#snippet brushes(list: PaletteBrush[])}
	{#if layout === "grid"}
		<div
			class="cells"
			bind:clientWidth={cellsWidth}
			style="--cell:{cellsFit.size}px;grid-template-columns:repeat({cellsFit.columns}, {cellsFit.size}px)"
		>
			{#each list as brush (brush.name)}{@render brushCell(brush)}{/each}
		</div>
	{:else}
		{#each list as brush (brush.name)}{@render brushRow(brush)}{/each}
	{/if}
{/snippet}

{#snippet stampCards(list: PaletteBrush[])}
	{#if list.length}
		<div class="m-sect">Groups<span class="grow"></span>{list.length}</div>
		<div class="stamps">
			{#each list as brush (brush.name)}
				{@const choice = brushSel(brush)}
				<button
					class="stamp"
					class:on={isBrushActive(choice)}
					title="{brush.name} · {brush.preview?.w}×{brush.preview?.h} tiles · double-click to edit"
					onclick={() => selectBrush(choice)}
					ondblclick={() => editBrush(brush)}
					oncontextmenu={(event) => brushMenu(event, brush)}
				>
					{#if brush.preview}<BrushPreview preview={brush.preview} />{/if}
					<span class="m-name">{brush.name}</span>
				</button>
			{/each}
		</div>
	{/if}
{/snippet}

{#snippet itemCell(id: number)}
	{@const choice = itemSel(id)}
	<button
		class="m-cell"
		class:on={isBrushActive(choice)}
		title="{map.items?.name(id)} · {id}"
		onclick={() => selectBrush(choice)}
		oncontextmenu={(event) => itemMenu(event, id)}
	>
		<span class="t-slot"><ItemIcon {id} size={32 * zoom} crisp /></span>
	</button>
{/snippet}

{#snippet itemRow(id: number)}
	{@const choice = itemSel(id)}
	<button
		class="m-row"
		class:on={isBrushActive(choice)}
		title="{map.items?.name(id)} · {id}"
		onclick={() => selectBrush(choice)}
		oncontextmenu={(event) => itemMenu(event, id)}
	>
		<span class="t-slot"><ItemIcon {id} size={24} /></span>
		<span class="m-name">{map.items?.name(id) || "no name"}</span>
		<span class="m-meta">{id}</span>
	</button>
{/snippet}

{#snippet creatureCell(creature: CreatureType)}
	{@const choice = creatureSel(creature)}
	<button
		class="m-cell"
		class:on={isBrushActive(choice)}
		title="{creature.name}{creature.npc ? ' · NPC' : ''}"
		onclick={() => selectBrush(choice)}
		oncontextmenu={(event) => creatureMenu(event, creature)}
	>
		<span class="t-slot"
			>{#if creature.outfit.lookType || creature.outfit.lookItem}<ItemIcon
					outfit={creature.outfit.lookItem ? 0 : creature.outfit.lookType}
					id={creature.outfit.lookItem}
					size={32 * zoom}
					crisp
				/>{:else}<span class="initials">{creature.name.slice(0, 2)}</span>{/if}</span
		>
	</button>
{/snippet}

{#snippet creatureRow(creature: CreatureType)}
	{@const choice = creatureSel(creature)}
	<button
		class="m-row"
		class:on={isBrushActive(choice)}
		onclick={() => selectBrush(choice)}
		oncontextmenu={(event) => creatureMenu(event, creature)}
	>
		<span class="t-slot"
			><ItemIcon
				outfit={creature.outfit.lookItem ? 0 : creature.outfit.lookType}
				id={creature.outfit.lookItem}
				size={24}
			/></span
		>
		<span class="m-name">{creature.name}</span>
		{#if creature.npc}<span class="m-meta">NPC</span>{/if}
	</button>
{/snippet}

{#snippet noMatch()}
	<div class="m-empty">
		<span>Nothing here matches “{query}”.</span>
		{#if set}<button class="t-btn" onclick={() => (collectionsByView[view] = "")}>Search all collections</button
			>{/if}
	</div>
{/snippet}

{#snippet noBrushes()}
	<div class="m-empty">
		<span>No brushes yet. Brushes place borders, connect walls and scatter decoration for you.</span>
		<button class="t-btn primary" onclick={() => (map.dialog = "data")}>Import brushes…</button>
		<span class="small">or <button class="link" onclick={newBrush}>make one</button>; every item is in Items.</span>
	</div>
{/snippet}

<div class="lib" bind:this={libraryRoot} style="--zoom:{zoom}" {onwheel}>
	<div class="bar">
		<span class="grow"><SearchField bind:value={query} placeholder="Search by name or id" /></span>
		{#if layout === "grid"}
			<span class="zoom" title="Icon size (Ctrl+wheel over the grid)"
				><Slider bind:value={zoom} min={1} max={MAX_ZOOM} width={56} /><span class="dim">{zoom}×</span></span
			>
		{/if}
		<button
			class="t-icon-btn"
			title={layout === "grid" ? "Show as a list, with names" : "Show as a grid of icons"}
			onclick={toggleLayout}><Icon name={layout === "grid" ? "list" : "grid"} /></button
		>
	</div>

	<div class="t-tabs views" role="tablist">
		{#each VIEWS as tab}
			<button
				class="t-tab"
				role="tab"
				class:on={view === tab.id}
				aria-selected={view === tab.id}
				title={tab.title}
				onclick={() => (view = tab.id)}
				>{tab.label}{#if search}<span class="count" class:none={!counts[tab.id]}>{counts[tab.id]}</span
					>{/if}</button
			>
		{/each}
	</div>

	{#if map.favorites.length}
		<div class="favs" title="Favorites (right-click any item to remove)">
			<span class="fav-star" title="Favorites">★</span>
			{#each map.favorites as fav}
				<button
					class="m-cell small"
					class:on={isBrushActive(fav)}
					title="★ {fav.label} (right-click to remove)"
					onclick={() => selectBrush(fav)}
					oncontextmenu={(event) => {
						event.preventDefault();
						toggleFav(fav);
					}}
				>
					<span class="t-slot"
						><ItemIcon
							id={fav.look ?? fav.item ?? 0}
							outfit={fav.kind === "creature" ? creatureOutfit(fav.creature) : 0}
						/></span
					>
				</button>
			{/each}
		</div>
	{/if}

	{#if view !== "creatures" && tabSets.length}
		<div class="bar" title="Collections are the tilesets of your brush data; the tabs below filter items by kind">
			<span class="t-label dim">Collection</span>
			<Select
				grow
				value={activeCollection}
				options={collections}
				maxItems={16}
				onchange={(value) => (collectionsByView[view] = value)}
			/>
			{#if view !== "items"}<button class="t-icon-btn" title="New brush" onclick={newBrush}
					><Icon name="plus" /></button
				>{/if}
		</div>
	{/if}

	{#if loadingData}
		<div class="m-body t-panel">
			<div class="m-empty" role="status">
				{#if map.data?.error}
					<span>{map.data.error}</span>
					<button class="t-btn primary" onclick={() => loadMapData(true)}>Retry</button>
					<button class="t-btn" onclick={() => (map.dialog = "data")}>Server data…</button>
				{:else}
					<span class="busy"><span class="t-spinner"></span>Loading items…</span>
				{/if}
			</div>
		</div>
	{:else if view === "terrain"}
		<div class="m-body t-panel m-scroll">
			{#each TERRAIN_GROUPS as group}
				{@const list = terrain.filter((brush) => group.kinds.includes(brush.kind))}
				{#if list.length}
					<div class="m-sect">{group.label}</div>
					{@render brushes(list)}
				{/if}
			{/each}
			{#if !terrain.length}
				{#if search}{@render noMatch()}{:else if allBrushes.length}<div class="m-empty">
						No terrain in this collection.
					</div>{:else}{@render noBrushes()}{/if}
			{:else if !search}
				{@const optionalBorder = { kind: "optionalBorder", label: "Optional border" }}
				<div class="m-sect">Tools</div>
				<button
					class="m-row"
					class:on={isBrushActive(optionalBorder)}
					title="Adds the optional border of a ground (like the gravel around mountains) where you paint"
					onclick={() => selectBrush(optionalBorder)}
				>
					<span class="m-swatch opt"></span><span class="m-name">Optional border</span>
				</button>
			{/if}
		</div>
	{:else if view === "decor"}
		<div class="m-body t-panel m-scroll">
			{@render brushes(decor.filter((brush) => !brush.preview))}
			{@render stampCards(decor.filter((brush) => !!brush.preview))}
			{#if !decor.length}
				{#if search}{@render noMatch()}{:else if allBrushes.length}<div class="m-empty">
						No decoration in this collection.
					</div>{:else}{@render noBrushes()}{/if}
			{/if}
		</div>
	{:else if view === "items"}
		<div class="t-tabs kinds" role="tablist">
			{#each ITEM_KINDS as kindTab}
				<button
					class="t-tab"
					role="tab"
					class:on={itemKind === kindTab.id}
					aria-selected={itemKind === kindTab.id}
					title={kindTab.title}
					onclick={() => (itemKind = kindTab.id)}>{kindTab.label}</button
				>
			{/each}
		</div>
		<div class="m-body t-panel" class:grid-host={layout === "grid"} class:m-scroll={layout === "list"}>
			{#if items.length && layout === "list"}
				<VirtualRows bind:this={itemRows} {items} row={itemRow} />
			{:else if items.length}
				<VirtualGrid
					count={items.length}
					cellWidth={cellSize}
					cellHeight={cellSize}
					gap={2}
					fill
					scrollTo={revealIndex}
				>
					{#snippet cell(i)}{@render itemCell(items[i])}{/snippet}
				</VirtualGrid>
			{:else if search}
				{@render noMatch()}
			{:else}
				<div class="m-empty">No items of this kind here.</div>
			{/if}
		</div>
	{:else}
		<div class="t-tabs kinds" role="tablist">
			<button
				class="t-tab"
				role="tab"
				class:on={who === "all"}
				aria-selected={who === "all"}
				onclick={() => (who = "all")}>All</button
			>
			<button
				class="t-tab"
				role="tab"
				class:on={who === "monster"}
				aria-selected={who === "monster"}
				onclick={() => (who = "monster")}>Monsters</button
			>
			<button
				class="t-tab"
				role="tab"
				class:on={who === "npc"}
				aria-selected={who === "npc"}
				onclick={() => (who = "npc")}>NPCs</button
			>
		</div>
		<div class="m-body t-panel m-scroll">
			{#if !search}
				<div class="m-sect">Spawn areas</div>
				<button
					class="m-row"
					class:on={isBrushActive({ kind: "spawn", label: "" })}
					title="Drag on the map: the brush size is the radius"
					onclick={() => selectBrush({ kind: "spawn", label: "Spawn area" })}
				>
					<span class="m-swatch spawn"></span><span class="m-name"
						>{separate ? "Monster spawn area" : "Spawn area"}</span
					>
				</button>
				{#if separate}
					<button
						class="m-row"
						class:on={isBrushActive({ kind: "spawnNpc", label: "" })}
						onclick={() => selectBrush({ kind: "spawnNpc", label: "NPC spawn area" })}
					>
						<span class="m-swatch npc"></span><span class="m-name">NPC spawn area</span>
					</button>
				{/if}
			{/if}
			{#if shownCreatures.length}
				<div class="m-sect">
					{who === "npc" ? "NPCs" : who === "monster" ? "Monsters" : "Creatures"}<span class="grow"
					></span>{shownCreatures.length}
				</div>
				{#if layout === "grid"}
					<div
						class="cells"
						bind:clientWidth={cellsWidth}
						style="--cell:{cellsFit.size}px;grid-template-columns:repeat({cellsFit.columns}, {cellsFit.size}px)"
					>
						{#each shownCreatures as creature (creature.name)}{@render creatureCell(creature)}{/each}
					</div>
				{:else}
					<VirtualRows items={shownCreatures} row={creatureRow} />
				{/if}
			{:else if search}
				{@render noMatch()}
			{:else}
				<div class="m-empty">
					<span>No creatures yet. They are read from the monster and NPC files of your server.</span>
					<button class="t-btn" onclick={() => (map.dialog = "data")}>Choose the server folder…</button>
				</div>
			{/if}
		</div>
	{/if}

	<SuggestStrip />
	{#if map.recentBrushes.length}
		<div class="recent" title="Recently used: keys 1-9">
			{#each map.recentBrushes.slice(0, 9) as brush, i}
				<button
					class="m-cell small"
					class:on={isBrushActive(brush)}
					title="{i + 1}: {brush.label}"
					onclick={() => selectBrush(brush)}
				>
					<span class="t-slot"
						><ItemIcon
							id={brush.look ?? brush.item ?? 0}
							outfit={brush.kind === "creature" ? creatureOutfit(brush.creature) : 0}
						/></span
					>
					<span class="key">{i + 1}</span>
				</button>
			{/each}
		</div>
	{/if}
</div>

<style>
	.lib {
		flex: 1;
		min-height: 0;
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.cells {
		display: grid;
		justify-content: center;
		gap: 2px;
		padding: 2px 0;
	}
	/* Grid cells fill the width by whole even pixels and the icons grow by whole multiples
	   (see fitCells): the frame is a 1px line, so every size stays pixel perfect. */
	.cells .m-cell {
		width: var(--cell);
		height: var(--cell);
	}
	.grid-host .m-cell {
		width: 100%;
		height: 100%;
	}
	.cells .t-slot,
	.grid-host .t-slot {
		width: 100%;
		height: 100%;
		background: rgba(0, 0, 0, 0.3);
		border-style: solid;
		border-width: 1px;
		border-image: url("../../assets/ui/1pixel-down-frame.png") 1 / 1px repeat;
	}
	.initials {
		font-size: calc(11px * var(--zoom));
		color: var(--text-dim);
	}
	.zoom {
		display: inline-flex;
		align-items: center;
		gap: 3px;
	}
	.stamps {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(96px, 1fr));
		gap: 4px;
		padding: 2px;
	}
	.stamp {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: flex-end;
		gap: 3px;
		min-width: 0;
		padding: 4px;
		background: rgba(0, 0, 0, 0.2);
		border: 1px solid transparent;
		color: var(--text);
		font: inherit;
		cursor: pointer;
	}
	.stamp:hover {
		background: rgba(255, 255, 255, 0.06);
	}
	.stamp.on {
		background: var(--select);
		border-color: #b6b6b6;
		color: #fff;
	}
	.stamp .m-name {
		flex: none;
		max-width: 100%;
		font-size: 12px;
		text-align: center;
	}
	.count {
		margin-left: 4px;
		color: var(--gold);
		font: var(--fs-small) var(--font-small);
	}
	.count.none {
		color: var(--text-dim);
	}
	.bar {
		display: flex;
		gap: 4px;
		align-items: center;
	}
	.kinds {
		flex-wrap: wrap;
		gap: 2px;
	}
	.kinds > button {
		flex: 1 0 auto;
		min-width: 44px;
		font-size: 11px;
		padding: 0 4px;
	}
	.views > button {
		font-size: 12px;
		padding: 0 2px;
	}
	.dim {
		color: var(--text-dim);
		font-size: 12px;
	}
	.grid-host {
		display: flex;
	}
	.recent {
		display: flex;
		gap: 1px;
		flex: none;
		overflow: hidden;
	}
	.favs {
		display: flex;
		align-items: center;
		gap: 2px;
		flex: none;
		overflow-x: auto;
		padding: 2px 3px;
		border: 1px solid rgba(255, 255, 255, 0.08);
		border-radius: 4px;
		background: rgba(0, 0, 0, 0.22);
	}
	.fav-star {
		color: var(--gold, #e9b46a);
		font-size: 12px;
		padding: 0 2px;
		flex: none;
	}
	.favs .small,
	.recent .small {
		width: 30px;
		height: 30px;
		flex: none;
	}
	.key {
		position: absolute;
		right: 1px;
		bottom: 0;
		font: var(--fs-small) / 10px var(--font-small);
		color: var(--text-dim);
		text-shadow: 1px 1px 0 #000;
	}
	.small {
		font-size: 12px;
	}
	.link {
		background: none;
		border: 0;
		padding: 0;
		color: var(--gold);
		font: inherit;
		cursor: pointer;
		text-decoration: underline;
	}
	.opt {
		background: #a87;
	}
	.spawn {
		background: rgba(255, 90, 90, 0.35);
		border-color: #f66;
	}
	.npc {
		background: rgba(90, 160, 255, 0.35);
		border-color: #6af;
	}
	.busy {
		display: inline-flex;
		align-items: center;
		gap: 6px;
	}
</style>
