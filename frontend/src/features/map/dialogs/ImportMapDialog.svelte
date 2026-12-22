<script lang="ts">
	import { DialogService, Format, ProjectService, errorMessage, type Recent } from "../../../lib/api";
	import { OTB_FILTERS } from "../../../lib/commands/shared";
	import { MapService } from "../../../lib/map/data/api";
	import { edit, map } from "../../../lib/map/state.svelte";
	import { run, toast } from "../../../lib/state/app.svelte";
	import { prefs, recentDir, shortPath } from "../../../lib/state/prefs.svelte";
	import Dialog from "../../../lib/ui/Dialog.svelte";
	import NumberField from "../../../lib/ui/NumberField.svelte";
	import Select from "../../../lib/ui/Select.svelte";

	let path = $state("");
	let dx = $state(0);
	let dy = $state(0);
	let dz = $state(0);
	let houses = $state("merge");
	let replace = $state(false);
	let towns = $state(true);
	let busy = $state(false);

	/** The client of the map when it is of another server ("": the open client). */
	let clientPath = $state("");
	let otbPath = $state("");
	const clients = $derived(prefs.settings.recent ?? []);
	const client = $derived<Recent | null>(clients.find((recent) => recent.datPath === clientPath) ?? null);

	async function pickClient(datPath: string) {
		clientPath = datPath;
		otbPath = "";
		if (!datPath) return;
		try {
			const files = await ProjectService.Inspect(datPath);
			// Without its items.otb a map on server ids would be read as another one.
			const found = files.otbPath || (path ? (await MapService.PlanItemIDs(path)).foundOtb : "");
			if (clientPath === datPath) otbPath = found;
		} catch (err) {
			toast(errorMessage(err), "error");
		}
	}

	async function browseOtb() {
		const paths = await DialogService.OpenFiles("itemsOtb", "items.otb of the map", OTB_FILTERS, false);
		if (paths?.length) otbPath = paths[0];
	}

	async function browse() {
		const paths = await DialogService.OpenFiles(
			"importMap",
			"Map to import",
			[{ name: "Maps (*.otbm, *.otmap)", pattern: "*.otbm;*.otmap" }],
			false,
		);
		if (!paths?.length) return;
		path = paths[0];
		if (clientPath && !otbPath) await pickClient(clientPath);
	}

	/** Matches the items of a map of another server; the match dialog imports it. */
	async function matchItems(source: Recent) {
		const id = map.activeId;
		if (id === null) return;
		busy = true;
		const plan = await run("Matching items", () =>
			MapService.MatchImport(id, path, {
				client: {
					format: source.format === Format.FormatAssets ? Format.FormatAssets : Format.FormatDat,
					datPath: source.datPath,
					sprPath: source.sprPath,
					version: source.version,
					features: source.features,
					otbPath: null,
				},
				otbPath,
			}),
		);
		busy = false;
		if (!plan) return;
		if (map.dialog !== "import") {
			void MapService.CancelMatch(plan.token);
			return;
		}
		map.match = { plan, mapId: id, importOptions: { dx, dy, dz, houses, replace, towns } };
		map.dialog = "matchItems";
	}

	async function start() {
		if (client) return matchItems(client);
		busy = true;
		const change = await edit((id) => MapService.ImportMap(id, path, { dx, dy, dz, houses, replace, towns }));
		busy = false;
		if (change) {
			toast(`Imported ${change.count.toLocaleString()} tiles.`, "success");
			map.dialog = null;
		}
	}
</script>

<Dialog title="Import map" width={460} onclose={() => (map.dialog = null)}>
	<div class="col form">
		<div class="row">
			<input class="t-input grow" bind:value={path} placeholder="Map file" /><button
				class="t-btn"
				onclick={browse}>Browse…</button
			>
		</div>
		<div class="row">
			<span class="t-label lbl">Client</span>
			<Select
				grow
				value={clientPath}
				options={[
					{ value: "", label: "The open client (same item ids)" },
					...clients.map((recent) => ({
						value: recent.datPath,
						label: `${recent.version.name} · ${shortPath(recentDir(recent), 44)}`,
					})),
				]}
				onchange={pickClient}
			/>
		</div>
		{#if client}
			<div class="row">
				<span class="t-label lbl">items.otb</span>
				<input class="t-input grow" bind:value={otbPath} placeholder="None: the map is read as client ids" />
				<button class="t-btn" onclick={browseOtb}>Browse…</button>
			</div>
			<p class="t-label hint">
				The map is of another server: its items get the ids of yours, and you see them all before anything
				changes. A client that is not listed must be opened once first.
			</p>
		{/if}
		<div class="row">
			<span class="t-label lbl">Offset</span>
			<NumberField label="x" value={dx} min={-65535} max={65535} width={56} onchange={(value) => (dx = value)} />
			<NumberField label="y" value={dy} min={-65535} max={65535} width={56} onchange={(value) => (dy = value)} />
			<NumberField label="z" value={dz} min={-15} max={15} width={32} onchange={(value) => (dz = value)} />
		</div>
		<div class="row">
			<span class="t-label lbl">Houses</span>
			<Select
				grow
				value={houses}
				options={[
					{ value: "merge", label: "Keep their ids" },
					{ value: "renumber", label: "Give them new ids" },
					{ value: "skip", label: "Leave houses out" },
				]}
				onchange={(value) => (houses = value)}
			/>
		</div>
		<label class="row"
			><input class="t-check" type="checkbox" bind:checked={replace} />Replace existing tiles (otherwise items are
			added)</label
		>
		<label class="row"
			><input class="t-check" type="checkbox" bind:checked={towns} />Add missing towns and waypoints</label
		>
		<p class="t-label hint">Spawns and creatures come along. One undo step reverts the whole import.</p>
	</div>
	{#snippet footer()}
		<button class="t-btn primary" disabled={!path || busy} onclick={start}
			>{client ? "Match items…" : "Import"}</button
		>
		<button class="t-btn" onclick={() => (map.dialog = null)}>Cancel</button>
	{/snippet}
</Dialog>

<style>
	.form {
		gap: 8px;
	}
	.lbl {
		width: 60px;
		flex: none;
	}
	.hint {
		margin: 0;
		font-size: 12px;
	}
</style>
