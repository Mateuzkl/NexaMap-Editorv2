<script lang="ts">
	import { onMount, untrack } from "svelte";
	import { errorMessage } from "../../../lib/api";
	import {
		MapService,
		samePos,
		type RoomMaterials,
		type RoomOptions,
		type RoomPreview,
	} from "../../../lib/map/data/api";
	import { applyChange, map } from "../../../lib/map/state.svelte";
	import { toast } from "../../../lib/state/app.svelte";
	import Dialog from "../../../lib/ui/Dialog.svelte";
	import ItemIcon from "../ItemIcon.svelte";
	import ItemPicker from "../ItemPicker.svelte";

	const origin = untrack(() => map.active!);
	const box = origin.selectionBox!;
	const width = box.to.x - box.from.x + 1;
	const height = box.to.y - box.from.y + 1;
	const sides: Record<string, string> = { north: "Norte", east: "Leste", south: "Sul", west: "Oeste" };
	const layouts = [
		{ key: "room", title: "Sala", hint: "Interior livre", min: 5, long: 5 },
		{ key: "hall", title: "Salão", hint: "Colunas · 7 × 7", min: 7, long: 7 },
		{ key: "corridor", title: "Corredor", hint: "Duas salas · 11 × 7", min: 7, long: 11 },
	];

	let materials = $state.raw<RoomMaterials>();
	let layout = $state("room");
	let entrance = $state("auto");
	let door = $state(true);
	let floor = $state(0);
	let wall = $state("");
	let wallItem = $state(0);
	let decoration = $state(0);
	let pillar = $state(0);
	let carpet = $state("");
	const carpetFits = $derived(Math.min(width, height) >= 7 && (layout !== "hall" || Math.min(width, height) >= 9));
	let replace = $state(false);
	let saving = $state(false);
	let error = $state("");
	let preview = $state.raw<RoomPreview | null>(null);

	const stale = $derived(
		map.activeId !== origin.id ||
			map.active?.rev !== origin.rev ||
			!samePos(map.roomBox?.from, box.from) ||
			!samePos(map.roomBox?.to, box.to),
	);
	const wallLook = $derived(map.palette?.brushes?.find((b) => b?.kind === "wall" && b.name === wall)?.look);
	const options = $derived<RoomOptions>({
		box,
		rev: origin.rev,
		layout,
		entrance,
		floor,
		wall,
		wallItem,
		door: !!wall && door,
		decoration,
		pillar: layout === "hall" ? pillar : 0,
		carpet: carpetFits ? carpet : "",
	});
	const canApply = $derived(!!preview && !stale && !saving && (!preview.replaced || replace));

	onMount(() => {
		void MapService.RoomMaterials(origin.id)
			.then((data) => {
				materials = data;
				floor = data.floor;
				pillar = data.pillar;
				carpet = data.carpets?.find((name) => name.toLowerCase() === "red carpet") ?? "";
				wall = data.walls?.[0] ?? "";
				wallItem = data.wallItem;
			})
			.catch((err) => (error = errorMessage(err)));
	});

	$effect(() => {
		if (!materials || stale) return;
		const request = options;
		preview = null;
		replace = false;
		error = "";
		let cancelled = false;
		const timer = window.setTimeout(async () => {
			try {
				const result = await MapService.PreviewRoom(origin.id, request);
				if (!cancelled) preview = result;
			} catch (err) {
				if (!cancelled) error = errorMessage(err);
			}
		}, 100);
		return () => {
			cancelled = true;
			clearTimeout(timer);
		};
	});

	function close() {
		if (!saving) map.dialog = null;
	}

	async function apply() {
		if (!canApply) return;
		saving = true;
		try {
			const change = await MapService.GenerateRoom(origin.id, options, replace);
			applyChange(origin.id, change);
			toast(`Sala criada em ${change.count} tiles. Ctrl+Z desfaz a sala inteira.`);
			map.dialog = null;
		} catch (err) {
			error = errorMessage(err);
		} finally {
			saving = false;
		}
	}
</script>

<Dialog title="Gerar sala na seleção" width={780} onclose={close}>
	<div class="summary">
		<strong>{width} × {height} tiles</strong>
		<span>X {box.from.x}–{box.to.x} · Y {box.from.y}–{box.to.y} · Z {box.from.z}</span>
	</div>
	<div class="layouts">
		{#each layouts as model}
			<button
				class:chosen={layout === model.key}
				aria-pressed={layout === model.key}
				disabled={saving || Math.min(width, height) < model.min || Math.max(width, height) < model.long}
				onclick={() => {
					layout = model.key;
					entrance = "auto";
				}}
			>
				<strong>{model.title}</strong><small>{model.hint}</small>
			</button>
		{/each}
	</div>
	<div class="body">
		<fieldset disabled={!materials || saving}>
			<div class="field">
				Piso
				<ItemPicker bind:value={floor} placeholder="Nome ou ID do piso" />
			</div>
			<label class="field"
				>Parede
				<select class="t-input" bind:value={wall}>
					{#each materials?.walls ?? [] as name}<option value={name}>{name}</option>{/each}
					<option value="">Usar um ID fixo…</option>
				</select>
			</label>
			{#if !wall}
				<ItemPicker bind:value={wallItem} placeholder="ID de um bloco sólido" />
			{:else}
				<div class="row"><ItemIcon id={wallLook} size={26} /><small>Cantos e junções automáticos</small></div>
			{/if}
			<label class="field"
				>Entrada
				<select class="t-input" bind:value={entrance}>
					<option value="auto">Automática</option>
					{#each Object.entries(sides) as [key, name]}
						<option
							value={key}
							disabled={layout === "corridor" &&
								(key === "north" || key === "south" ? width : height) < 11}>{name}</option
						>
					{/each}
				</select>
			</label>
			<label class="row"
				><input type="checkbox" disabled={!wall} bind:checked={door} /> Usar porta se disponível</label
			>
			{#if layout === "hall"}
				<div class="field">
					<div class="row">
						Coluna
						{#if pillar}<button class="t-btn" onclick={() => (pillar = 0)}>Usar parede</button>{/if}
					</div>
					<ItemPicker bind:value={pillar} placeholder="Usar a parede da sala" />
				</div>
			{/if}
			{#if materials?.carpets?.length && carpetFits}
				<label class="field"
					>Tapete
					<select class="t-input" bind:value={carpet}>
						<option value="">Sem tapete</option>
						{#each materials.carpets as name}<option value={name}>{name}</option>{/each}
					</select>
				</label>
			{/if}
			<div class="field">
				<div class="row">
					Decoração dos cantos
					{#if decoration}<button class="t-btn" onclick={() => (decoration = 0)}>Limpar</button>{/if}
				</div>
				<ItemPicker bind:value={decoration} placeholder="Opcional · nome ou ID" />
			</div>
		</fieldset>
		<div class="preview">
			<div class="stage">
				{#if stale}
					<span>Seleção alterada. Feche e marque a área novamente.</span>
				{:else if preview}
					<img src={preview.image} alt="Prévia da sala com os sprites do cliente" />
				{:else if !error}
					<span>{materials ? "Gerando prévia…" : "Carregando materiais…"}</span>
				{:else}
					<span>Ajuste os materiais para gerar a prévia.</span>
				{/if}
			</div>
			{#if preview && !stale}
				<div class="row">
					<strong>Entrada ao {sides[preview.entrance].toLowerCase()}</strong> ·
					{preview.doorId ? `Porta ${preview.doorId}` : "Passagem livre"}
				</div>
				{#if !preview.outsideWalkable}
					<small class="warn">O tile externo não tem passagem. Conecte a entrada ao mapa.</small>
				{/if}
			{/if}
		</div>
	</div>
	{#if error}<div class="error" role="alert">{error}</div>{/if}
	{#if preview?.replaced && !stale}
		<label class="row warn"
			><input type="checkbox" bind:checked={replace} disabled={saving} />
			Substituir os objetos existentes na área ({preview.replaced})</label
		>
	{/if}
	{#snippet footer()}
		<small class="grow">O piso da seleção será substituído. Ctrl+Z desfaz tudo.</small>
		<button class="t-btn" disabled={saving} onclick={close}>Cancelar</button>
		<button class="t-btn primary" disabled={!canApply} onclick={apply}
			>{saving ? "Aplicando…" : "Aplicar sala"}</button
		>
	{/snippet}
</Dialog>

<style>
	.summary,
	.row,
	.layouts {
		display: flex;
		align-items: center;
		gap: 7px;
	}
	.summary {
		justify-content: space-between;
		margin: 5px 0 10px;
	}
	.summary strong,
	.chosen strong,
	.warn {
		color: var(--gold);
	}
	.layouts button {
		display: grid;
		gap: 4px;
		flex: 1;
		padding: 8px;
		color: inherit;
		font: inherit;
		background: rgba(0, 0, 0, 0.16);
		border: 1px solid #435361;
		border-radius: 5px;
		cursor: pointer;
	}
	.layouts button.chosen,
	.layouts button:hover:not(:disabled) {
		background: rgba(86, 128, 158, 0.24);
		border-color: #92b5c8;
	}
	.layouts button:disabled {
		opacity: 0.45;
		cursor: default;
	}
	.body {
		display: grid;
		grid-template-columns: 245px minmax(0, 1fr);
		gap: 14px;
		margin: 12px 0;
	}
	fieldset,
	.field,
	.preview {
		display: flex;
		flex-direction: column;
		min-width: 0;
		gap: 6px;
	}
	fieldset {
		padding: 0;
		border: 0;
		margin: 0;
		gap: 10px;
	}
	select {
		width: 100%;
	}
	.stage {
		flex: 1;
		min-height: 245px;
		background: #10171c;
		position: relative;
		display: grid;
		place-items: center;
		text-align: center;
		padding: 10px;
		border: 1px solid #40505a;
		border-radius: 5px;
	}
	.stage img {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		object-fit: contain;
		image-rendering: pixelated;
	}
	small {
		font-size: 11px;
		opacity: 0.84;
	}
	.grow {
		align-self: center;
	}
	.error {
		margin: 8px 0;
		color: #fda4a4;
	}
	@media (max-width: 650px) {
		.body {
			grid-template-columns: 1fr;
		}
		.summary {
			flex-wrap: wrap;
		}
	}
</style>
