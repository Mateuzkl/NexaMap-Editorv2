<script lang="ts">
	import { onMount, untrack } from "svelte";
	import { errorMessage } from "../../../lib/api";
	import {
		MapService,
		samePos,
		type AreaStyle,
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
		{ key: "dungeon", title: "Salas", hint: "Cômodos com portas" },
		{ key: "teleport", title: "Sala de TP", hint: "Portais e luzes" },
		{ key: "cave", title: "Caverna", hint: "Túneis e câmaras" },
		{ key: "mountain", title: "Montanha", hint: "Rochas e trilhas" },
		{ key: "forest", title: "Floresta", hint: "Vegetação e lagos" },
		{ key: "borders", title: "Só bordas", hint: "Ajustar contornos" },
		{ key: "decorate", title: "Só decorar", hint: "Manter o terreno" },
	];

	let materials = $state.raw<RoomMaterials>();
	let mode = $state("cave");
	let interior = $state("dungeon");
	const layout = $derived(mode === "dungeon" ? interior : mode);
	const generated = $derived(["cave", "mountain", "forest", "dungeon"].includes(layout));
	const existing = $derived(mode === "borders" || mode === "decorate");
	const built = $derived(mode === "dungeon" || mode === "teleport");
	const outdoors = $derived(!built && !existing);
	let borderStyle = $state("auto");
	let peak = $state(true);
	let decoratePeak = $state(true);
	let seed = $state(newSeed());
	let scale = $state(11);
	let density = $state(19);
	let surface = $state("");
	let massif = $state("");
	let base = $state(0);
	let patch = $state("");
	let patchPath = $state(false);
	let portals = $state(0);
	let teleport = $state(0);
	let lamp = $state(0);
	// Styles are the materials the open map itself uses together.
	let style = $state.raw<AreaStyle>();
	const styles = $derived((materials?.styles ?? []).filter((s) => s.kind === (built ? "built" : mode)));
	const patches = $derived([
		...(style?.patches ?? []),
		...(materials?.surfaces ?? []).filter((name) => name !== surface && !style?.patches?.includes(name)),
	]);
	let objects = $state<number[]>([]);
	let collection = $state("cave");
	let extra = $state(0);
	const validSeed = $derived(Number.isInteger(seed) && seed >= 1 && seed <= 4294967295);

	function newSeed() {
		return Math.floor(Math.random() * 4294967295) + 1;
	}

	function palette(key: string) {
		collection = key;
		objects = [...((key === "style" ? style?.objects : materials?.objects?.[key]) ?? [])];
		extra = 0;
	}

	function useStyle(next: AreaStyle) {
		style = next;
		floor = next.floor;
		patch = "";
		if (next.wall) {
			wall = next.wall;
		} else {
			base = next.floor;
			surface = next.surface;
			massif = next.massif;
		}
		if (next.objects?.length) palette("style");
	}

	function choose(key: string) {
		mode = key;
		borderStyle = ["cave", "mountain", "borders"].includes(key) ? "cliffs" : "auto";
		entrance = "auto";
		density = key === "forest" ? 30 : 19;
		style = undefined;
		base = 0;
		patch = "";
		const surfaces = materials?.surfaces ?? [];
		const rocks = materials?.massifs ?? [];
		const preferred = key === "cave" ? "cave" : "grass";
		surface = surfaces.find((s) => s.toLowerCase() === preferred) ?? "";
		massif =
			rocks.find((s) => s.toLowerCase() === (key === "forest" ? "sea" : "mountain")) ??
			rocks.find((s) => s.toLowerCase().includes("mountain")) ??
			"";
		palette(key === "decorate" ? "forest" : key === "teleport" ? "dungeon" : key);
		if (styles[0]) useStyle(styles[0]);
	}

	function addObject(id: number) {
		if (id && !objects.includes(id) && objects.length < 64) objects = [...objects, id];
		extra = 0;
	}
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
		seed,
		scale,
		borderStyle,
		peak: mode === "mountain" && peak,
		decoratePeak: mode === "mountain" && decoratePeak,
		density,
		surface,
		massif,
		objects: [...objects],
		entrance,
		floor,
		wall,
		wallItem,
		door: !!wall && door,
		decoration,
		pillar: layout === "hall" ? pillar : 0,
		carpet: carpetFits ? carpet : "",
		base: surface ? base : 0,
		patch: outdoors ? patch : "",
		patchPath,
		hugging: materials?.hugging ?? [],
		portals: Number.isInteger(portals) ? portals : 0,
		teleport,
		lamp,
	});
	const canApply = $derived(validSeed && !!preview && !stale && !saving && (!preview.replaced || replace));

	onMount(() => {
		void MapService.RoomMaterials(origin.id)
			.then((data) => {
				materials = data;
				floor = data.floor;
				pillar = data.pillar;
				carpet = data.carpets?.find((name) => name.toLowerCase() === "red carpet") ?? "";
				wall = data.walls?.[0] ?? "";
				wallItem = data.wallItem;
				teleport = data.teleport;
				lamp = data.lamp;
				choose(mode);
			})
			.catch((err) => (error = errorMessage(err)));
	});

	$effect(() => {
		if (!materials || stale) return;
		const request = options;
		preview = null;
		replace = false;
		error = "";
		if (!validSeed) {
			error = "Use uma semente inteira de 1 a 4294967295.";
			return;
		}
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
			toast(`Área aplicada em ${change.count} tiles. Ctrl+Z desfaz tudo.`);
			map.dialog = null;
		} catch (err) {
			error = errorMessage(err);
		} finally {
			saving = false;
		}
	}
</script>

<Dialog title="Gerar área na seleção" width={960} onclose={close}>
	<div class="summary">
		<strong>{width} × {height} tiles</strong>
		<span>X {box.from.x}–{box.to.x} · Y {box.from.y}–{box.to.y} · Z {box.from.z}</span>
	</div>
	<div class="layouts">
		{#each layouts as model}
			<button
				class:chosen={mode === model.key}
				aria-pressed={mode === model.key}
				disabled={saving || !materials}
				onclick={() => choose(model.key)}
			>
				<strong>{model.title}</strong><small>{model.hint}</small>
			</button>
		{/each}
	</div>
	<div class="body">
		<fieldset disabled={!materials || saving}>
			{#if styles.length}
				<div class="field">
					Combinações do seu mapa
					<div class="styles">
						{#each styles as option (option)}
							<button
								class="style"
								class:chosen={style === option}
								aria-pressed={style === option}
								title="{option.wall || `${option.surface} + ${option.massif}`} · visto {option.count}×"
								onclick={() => useStyle(option)}
							>
								<ItemIcon id={option.floor} size={27} /><ItemIcon id={option.solid} size={27} />
							</button>
						{/each}
					</div>
				</div>
			{/if}
			{#if mode === "dungeon"}
				<label class="field"
					>Planta
					<select class="t-input" bind:value={interior} onchange={() => (entrance = "auto")}>
						<option value="dungeon">Cômodos com portas · aleatórios</option>
						<option value="room">Sala retangular</option>
						<option value="hall" disabled={Math.min(width, height) < 7}>Salão com colunas · 7 × 7</option>
						<option value="corridor" disabled={Math.min(width, height) < 7 || Math.max(width, height) < 11}
							>Corredor central · 11 × 7</option
						>
					</select>
				</label>
			{/if}
			{#if mode === "mountain"}
				<label class="field"
					>Formato
					<select class="t-input" bind:value={peak}>
						<option value={true}>Montanha isolada</option>
						<option value={false}>Cordilheira com trilha</option>
					</select>
				</label>
			{/if}
			{#if mode === "mountain" && massif}
				<label class="row"
					><input type="checkbox" bind:checked={decoratePeak} /> Decorar o topo da montanha</label
				>
			{/if}
			{#if generated || mode === "borders"}
				<label class="field"
					>Bordas do terreno
					<select aria-label="Bordas do terreno" class="t-input" bind:value={borderStyle}>
						<option value="auto">Automáticas</option>
						{#if mode !== "dungeon"}<option value="cliffs">Automáticas + encostas de montanha</option>{/if}
						{#if mode !== "borders"}<option value="off">Sem bordas</option>{/if}
					</select>
				</label>
			{/if}
			{#if mode === "borders"}
				<small>Recalcula laterais, cantos e diagonais dos terrenos da seleção com os pincéis do cliente.</small>
				<small
					>Inclua os dois lados da transição. Apenas as bordas conhecidas dentro da seleção serão ajustadas.</small
				>
			{/if}
			{#if generated}
				<label class="field"
					>{mode === "dungeon" ? "Terreno externo" : "Terreno"}
					<select class="t-input" bind:value={surface} onchange={() => (base = 0)}>
						<option value="">ID de piso…</option>
						{#each materials?.surfaces ?? [] as name}<option value={name}>{name}</option>{/each}
					</select>
				</label>
				{#if outdoors}
					<label class="field"
						>{mode === "forest" ? "Lagos e obstáculos" : "Rocha e bordas"}
						<select class="t-input" bind:value={massif}>
							<option value="">Bloco por ID…</option>
							{#each materials?.massifs ?? [] as name}<option value={name}>{name}</option>{/each}
						</select>
					</label>
					{#if !massif}
						<ItemPicker bind:value={wallItem} placeholder="ID do bloco sólido" />
					{/if}
				{/if}
				{#if outdoors}
					<label class="field"
						>Segundo piso
						<select class="t-input" bind:value={patch}>
							<option value="">Nenhum</option>
							{#each patches as name (name)}<option value={name}>{name}</option>{/each}
						</select>
					</label>
					{#if patch && !(mode === "mountain" && peak)}
						<label class="row"><input type="checkbox" bind:checked={patchPath} /> Usar como trilha</label>
					{/if}
				{/if}
				<label class="field"
					>{mode === "dungeon" ? "Tamanho dos cômodos" : "Escala do terreno"} · {scale}
					<input type="range" min="6" max="28" bind:value={scale} />
				</label>
			{/if}
			{#if mode === "teleport"}
				<label class="field"
					>Teleportes
					<input class="t-input" type="number" min="0" max="99" bind:value={portals} />
					<small>0 preenche a parede do fundo. Defina o destino de cada um depois.</small>
				</label>
				<div class="field">Portal <ItemPicker bind:value={teleport} placeholder="ID do teleporte" /></div>
				<div class="field">
					<div class="row">
						Luz entre os portais
						{#if lamp}<button class="t-btn" onclick={() => (lamp = 0)}>Limpar</button>{/if}
					</div>
					<ItemPicker bind:value={lamp} placeholder="Opcional · nome ou ID" />
				</div>
			{/if}
			{#if built || (outdoors && !surface)}
				<div class="field">
					Piso
					<ItemPicker bind:value={floor} placeholder="Nome ou ID do piso" />
				</div>
			{/if}
			{#if built}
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
					<div class="row">
						<ItemIcon id={wallLook} size={26} /><small>Cantos e junções automáticos</small>
					</div>
				{/if}
			{/if}
			{#if !existing}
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
			{/if}
			{#if built}
				<label class="row"
					><input type="checkbox" disabled={!wall} bind:checked={door} /> Usar porta se disponível</label
				>
				{#if layout !== "dungeon"}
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
				{/if}
			{/if}
			{#if mode !== "borders"}
				<div class="divider"></div>
				<label class="field"
					>Decoração · {density}%
					<input type="range" min="0" max="80" bind:value={density} />
				</label>
				<label class="field"
					>Conjunto de objetos
					<select class="t-input" value={collection} onchange={(e) => palette(e.currentTarget.value)}>
						{#if style?.objects?.length}<option value="style">Do seu mapa</option>{/if}
						{#each layouts.filter((t) => materials?.objects?.[t.key]) as t}<option value={t.key}
								>{t.title}</option
							>{/each}
					</select>
				</label>
				<div class="objects">
					{#each objects as id (id)}
						<button
							class="object"
							title="Remover {map.items?.name(id)} · {id}"
							aria-label="Remover item {id}"
							onclick={() => (objects = objects.filter((i) => i !== id))}
							><ItemIcon {id} size={27} /></button
						>
					{/each}
				</div>
				<div class="row">
					<small>{objects.length}/64 · Clique para remover</small>
					<button class="t-btn" onclick={() => palette(collection)}>Restaurar</button>
				</div>
				{#key objects}
					<ItemPicker bind:value={extra} onchange={addObject} placeholder="Adicionar nome ou ID…" />
				{/key}
			{/if}
		</fieldset>
		<div class="preview">
			{#if mode !== "borders"}
				<div class="row seed">
					<label class="row"
						>Semente <input
							aria-label="Semente"
							class="t-input"
							type="number"
							min="1"
							max="4294967295"
							bind:value={seed}
							disabled={saving}
						/></label
					>
					<button class="t-btn" disabled={saving} onclick={() => (seed = newSeed())}
						>Gerar outra versão</button
					>
				</div>
			{/if}
			<div class="stage">
				{#if stale}
					<span>Seleção alterada. Feche e marque a área novamente.</span>
				{:else if preview}
					<img src={preview.image} alt="Prévia da área com os sprites do cliente" />
				{:else if !error}
					<span>{materials ? "Gerando prévia…" : "Carregando materiais…"}</span>
				{:else}
					<span>Ajuste os materiais para gerar a prévia.</span>
				{/if}
			</div>
			{#if preview && !stale}
				<div class="row">
					{#if mode === "borders"}
						<strong>{preview.borders} tiles com bordas ajustadas</strong>
					{:else}
						<strong>{preview.objects} objetos adicionados</strong>
						{#if generated && borderStyle !== "off"}
							· {preview.borders} peças de borda{/if}
					{/if}
					{#if preview.entrance}
						· <span>Entrada ao {sides[preview.entrance].toLowerCase()}</span> ·
						{preview.doorId ? `Porta ${preview.doorId}` : "Passagem livre"}
						{#if preview.portals}· {preview.portals} teleportes{/if}
					{/if}
				</div>
				{#if outdoors && borderStyle !== "off" && !preview.borders}
					<small class="warn">Sem bordas compatíveis. Troque o terreno ou a rocha.</small>
				{/if}
				{#if preview.entrance && !preview.outsideWalkable}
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
		<small class="grow"
			>{existing ? "Preserva piso e objetos." : "Substitui o piso selecionado."} Ctrl+Z desfaz tudo.</small
		>
		<button class="t-btn" disabled={saving} onclick={close}>Cancelar</button>
		<button class="t-btn primary" disabled={!canApply} onclick={apply}
			>{saving ? "Aplicando…" : "Aplicar área"}</button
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
		grid-template-columns: 275px minmax(0, 1fr);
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
	.preview .row {
		flex-wrap: wrap;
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
	.body {
		height: clamp(320px, calc(100vh - 305px), 550px);
	}
	fieldset {
		overflow: auto;
		padding-right: 8px;
		scrollbar-width: thin;
	}
	.divider {
		border-top: 1px solid var(--ui-border, #536270);
	}
	.seed {
		justify-content: space-between;
		flex-wrap: wrap;
	}
	.seed input {
		width: 128px;
	}
	.styles {
		display: flex;
		flex-wrap: wrap;
		gap: 4px;
	}
	.style {
		cursor: pointer;
		display: flex;
		padding: 2px;
		background: rgba(0, 0, 0, 0.26);
		border: 1px solid var(--ui-border, #475564);
		border-radius: 4px;
	}
	.style.chosen,
	.style:hover {
		border-color: var(--gold);
	}
	.objects {
		display: flex;
		flex-wrap: wrap;
		gap: 4px;
	}
	.object {
		cursor: pointer;
		padding: 1px;
		display: grid;
		place-items: center;
		background: rgba(0, 0, 0, 0.26);
		border: 1px solid var(--ui-border, #475564);
		border-radius: 4px;
	}
	.object:hover {
		border-color: #fc817e;
	}
	input[type="range"] {
		width: 100%;
		accent-color: var(--ui-primary, #9581e9);
	}
	@media (max-width: 700px) {
		.body {
			height: auto;
		}
		.layouts {
			flex-wrap: wrap;
		}

		.body {
			grid-template-columns: 1fr;
		}
		.summary {
			flex-wrap: wrap;
		}
	}
</style>
