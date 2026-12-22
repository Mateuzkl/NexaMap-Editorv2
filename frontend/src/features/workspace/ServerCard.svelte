<script lang="ts">
	import { ResourceState } from "../../lib/api";
	import { workspace } from "./workspace.svelte";
	import "./source-card.css";

	const server = $derived(workspace.inspection?.server ?? null);

	const status = $derived.by(() => {
		if (workspace.scanning) return { label: "Scanning…", kind: "info" };
		if (!workspace.serverRoot) return { label: "Optional", kind: "neutral" };
		if (server?.state === ResourceState.ResourceMissing) return { label: "Missing", kind: "error" };
		if (server?.state === ResourceState.ResourceInvalid) return { label: "Error", kind: "error" };
		if (server?.state === ResourceState.ResourceFound) {
			const hasOtb = server.itemsOtb.state === ResourceState.ResourceFound;
			const hasXml = server.itemsXml.state === ResourceState.ResourceFound;
			if (hasOtb && hasXml) return { label: "Ready", kind: "ok" };
			return { label: "Partial", kind: "warn" };
		}
		return { label: "Optional", kind: "neutral" };
	});
</script>

<section class="ws-card ws-source" aria-label="Server configuration">
	<header class="ws-card-head">
		<div class="ws-card-title-group">
			<span class="ws-step">02</span>
			<div>
				<h2 class="ws-card-title">SERVER</h2>
				<p class="ws-card-sub">Auto-detect `items.otb`, `items.xml`, maps &amp; creatures</p>
			</div>
		</div>
		<span class="ws-status ws-status-{status.kind}">{status.label}</span>
	</header>

	<div class="ws-card-actions">
		<button type="button" class="ws-btn ws-btn-secondary" onclick={() => workspace.pickServerFolder()}>
			{workspace.serverRoot ? "Change Server Folder" : "Select Server Folder"}
		</button>
		{#if workspace.serverRoot}
			<button type="button" class="ws-btn ws-btn-ghost" onclick={() => workspace.clearServer()}>Clear</button>
		{/if}
	</div>

	{#if workspace.serverRoot}
		<div class="ws-path-box" title={workspace.serverRoot}>
			<span class="ws-path-label">Root</span>
			<span class="ws-path-value">{workspace.serverRoot}</span>
		</div>
	{/if}

	{#if server?.error}
		<div class="ws-alert ws-alert-warn">{server.error}</div>
	{:else if server && server.state === ResourceState.ResourceFound}
		<div class="ws-meta-grid">
			<div class="ws-meta-item" title={server.profileNote}>
				<span class="ws-meta-k">Detected Profile</span>
				<span class="ws-meta-v"><strong>{server.profile}</strong></span>
			</div>
			<div class="ws-meta-item">
				<span class="ws-meta-k">Detected Maps</span>
				<span class="ws-meta-v">{server.maps?.length ?? 0}</span>
			</div>
			{#if server.serverDir}
				<div class="ws-meta-item full" title={server.serverDir}>
					<span class="ws-meta-k">Data Directory</span>
					<span class="ws-meta-v mono">{server.serverDir}</span>
				</div>
			{/if}
		</div>
	{:else}
		<p class="ws-empty-hint">
			Optional for Object Editor and ClientID maps. Select your server folder to automatically discover
			`items.otb`, `items.xml`, `.otbm`/`.otmap` maps, monsters, and NPCs.
		</p>
	{/if}
</section>

<style>
	.ws-source {
		--ws-accent: var(--ui-link);
	}
</style>
