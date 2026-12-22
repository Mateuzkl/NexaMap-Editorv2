<script lang="ts">
	import { onDestroy } from "svelte";
	import { errorMessage } from "../../../lib/api";
	import { MapService, type MatchItem } from "../../../lib/map/data/api";
	import {
		acceptSuggestions,
		filterItems,
		isOpen,
		isSure,
		leaveOutMissing,
		targetOf,
		toList,
		type Choices,
		type MatchFilter,
	} from "../../../lib/map/editor/itemMatch";
	import { edit, map } from "../../../lib/map/state.svelte";
	import { toast } from "../../../lib/state/app.svelte";
	import Dialog from "../../../lib/ui/Dialog.svelte";
	import VirtualRows from "../../../lib/ui/VirtualRows.svelte";
	import ItemIcon from "../ItemIcon.svelte";
	import ItemPicker from "../ItemPicker.svelte";

	const { plan, mapId, importOptions } = map.match!;
	const items = plan.items ?? [];
	const LABELS: Record<string, string> = {
		same: "Same id",
		changed: "New id",
		check: "Check",
		similar: "Alike",
		missing: "Not found",
	};

	let choices = $state.raw<Choices>({});
	let query = $state("");
	let filter = $state<MatchFilter>(items.some((item) => !isSure(item)) ? "open" : "all");
	let busy = $state(false);
	let applied = false;

	const nameOf = (id: number) => (id ? (map.items?.name(id) ?? "") : "");
	const shown = $derived(filterItems(items, filter, query, nameOf));
	const open = $derived(items.filter((item) => isOpen(item, choices)));
	const identical = $derived(open.filter((item) => item.to && item.state === "check").length);
	const alike = $derived(open.filter((item) => item.to && item.state === "similar").length);
	const missing = $derived(open.length - identical - alike);
	const leftOut = $derived(items.filter((item) => !isOpen(item, choices) && !targetOf(item, choices)).length);
	const filters = $derived<[MatchFilter, string, number][]>([
		["open", "To check", items.filter((item) => !isSure(item)).length],
		["changed", "New id", items.filter((item) => item.state === "changed").length],
		["same", "Same id", items.filter((item) => item.state === "same").length],
		["all", "All", items.length],
	]);

	onDestroy(() => {
		// A plan can hold a whole map.
		if (!applied) void MapService.CancelMatch(plan.token);
		map.match = null;
	});

	const close = () => (map.dialog = null);

	function choose(item: MatchItem, to: number) {
		choices = { ...choices, [item.id]: to };
	}

	async function apply() {
		if (map.activeId !== mapId) {
			toast("Another map is shown now: go back to the one the items were matched for.", "error");
			return;
		}
		busy = true;
		const list = toList(choices);
		if (importOptions) {
			const change = await edit((id) => MapService.ApplyImportMatch(id, plan.token, list, importOptions));
			applied = !!change;
			if (change) toast(`Imported ${change.count.toLocaleString()} tiles.`, "success");
		} else {
			try {
				const warning = await MapService.ApplyClipboardMatch(mapId, plan.token, list);
				applied = true;
				if (warning) toast(warning, "error");
				map.clipboardRev++;
				map.pasting = true;
				map.tool = "select";
			} catch (err) {
				toast(errorMessage(err), "error");
			}
		}
		busy = false;
		if (applied) close();
	}
</script>

<Dialog title={importOptions ? "Import from another server" : "Paste from another server"} width={980} onclose={close}>
	<div class="wrap">
		<p class="t-label intro">
			The same number is another item in each server, so the items are matched by picture and type. Only identical
			ones without any doubt change by themselves.
		</p>
		<div class="servers">
			<span class="t-label">From</span><span class="path" title={plan.source}>{plan.source}</span>
			<span class="t-label">To</span><span class="path" title={plan.target}>{plan.target}</span>
		</div>
		{#each plan.warnings ?? [] as warning, i (i)}<div class="warn">{warning}</div>{/each}
		<div class="row bar">
			{#each filters as [value, label, count] (value)}
				<button class="t-btn" class:primary={filter === value} onclick={() => (filter = value)}
					>{label} ({count.toLocaleString()})</button
				>
			{/each}
			<input class="t-input grow" bind:value={query} placeholder="Search by name or id" />
		</div>
		<div class="list">
			{#key filter}
				<VirtualRows items={shown}>
					{#snippet row(item)}
						{@const to = targetOf(item, choices)}
						{@const waiting = isOpen(item, choices)}
						<div class="item" class:waiting>
							<span class="t-slot pic">
								{#if item.image}<img class="pixel" src={item.image} alt="" />{:else}?{/if}
							</span>
							<span class="text">
								<span class="name" title={item.name}>{item.name || `item ${item.id}`}</span>
								<span class="sub">{item.id} · ×{item.count.toLocaleString()}</span>
							</span>
							<span class="arrow">→</span>
							<ItemPicker
								width={210}
								value={to}
								placeholder={waiting ? "Choose an item…" : "Left out"}
								onchange={(id) => choose(item, id)}
							/>
							<span class="options">
								{#each (item.options ?? []).filter((id) => id !== to).slice(0, 4) as id (id)}
									<button
										class="t-btn opt"
										title="{nameOf(id)} ({id})"
										onclick={() => choose(item, id)}><ItemIcon {id} size={26} /></button
									>
								{/each}
							</span>
							<span class="text state" title={item.reason}>
								<span class={waiting ? "need" : "ok"}>
									{#if waiting}{LABELS[item.state]}
									{:else if !to}Left out
									{:else if choices[item.id] !== undefined}Chosen
									{:else if item.remembered}Chosen before
									{:else}{LABELS[item.state]}{/if}
								</span>
								<span class="sub">{waiting ? item.reason : ""}</span>
							</span>
							{#if waiting && item.to}
								<button class="t-btn" onclick={() => choose(item, item.to)}>Accept</button>
							{/if}
							<button class="t-btn" disabled={!waiting && !to} onclick={() => choose(item, 0)}
								>Leave out</button
							>
						</div>
					{/snippet}
				</VirtualRows>
			{/key}
			{#if !shown.length}<div class="t-label none">No items here.</div>{/if}
		</div>
		<div class="row bar">
			<button
				class="t-btn"
				disabled={!identical}
				title="The picture is the same, but something else differs or several items look the same"
				onclick={() => (choices = acceptSuggestions(items, choices, "check"))}
				>Accept the identical ones ({identical.toLocaleString()})</button
			>
			<button
				class="t-btn"
				disabled={!alike}
				title="The picture is only alike: look through them first"
				onclick={() => (choices = acceptSuggestions(items, choices, "similar"))}
				>Accept the alike ones ({alike.toLocaleString()})</button
			>
			<button class="t-btn" disabled={!missing} onclick={() => (choices = leaveOutMissing(items, choices))}
				>Leave out what was not found ({missing.toLocaleString()})</button
			>
			<span class="t-label grow">
				{open.length ? `${open.length.toLocaleString()} still to choose.` : "Everything is chosen."}
				{leftOut ? `${leftOut.toLocaleString()} left out.` : ""}
			</span>
		</div>
	</div>
	{#snippet footer()}
		<button class="t-btn primary" disabled={busy || open.length > 0} onclick={apply}
			>{importOptions ? "Import" : "Paste"}</button
		>
		<button class="t-btn" onclick={close}>Cancel</button>
	{/snippet}
</Dialog>

<style>
	.wrap {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.intro {
		margin: 0;
		font-size: 12px;
	}
	.servers {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 2px 8px;
	}
	.path {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.warn {
		color: #d9a441;
		font-size: 12px;
	}
	.bar {
		flex-wrap: wrap;
	}
	.list {
		height: min(420px, 50vh);
		overflow-y: auto;
	}
	.item {
		display: flex;
		align-items: center;
		gap: 6px;
		height: 52px;
		padding: 0 4px;
		box-sizing: border-box;
		overflow: hidden;
	}
	.item.waiting {
		background: #d9a44114;
	}
	.pic {
		width: 34px;
		height: 34px;
		flex: none;
		display: inline-flex;
		align-items: center;
		justify-content: center;
	}
	.pic img {
		max-width: 32px;
		max-height: 32px;
		object-fit: contain;
	}
	.text {
		width: 130px;
		flex: none;
		display: flex;
		flex-direction: column;
		min-width: 0;
	}
	.state {
		width: auto;
		flex: 1;
	}
	.name,
	.sub {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.sub {
		color: var(--text-dim);
		font-size: 11px;
	}
	.options {
		display: flex;
		gap: 2px;
		width: 184px;
		flex: none;
	}
	.opt {
		padding: 1px;
	}
	.need {
		color: #d9a441;
	}
	.ok,
	.arrow {
		color: var(--text-dim);
	}
	.none {
		padding: 16px;
		text-align: center;
	}
</style>
