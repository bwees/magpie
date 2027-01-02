<script lang="ts">
	import { AGENTS_PATH } from '$lib/navigation/nav';
	import { onMount } from 'svelte';
	import Copy from '@lucide/svelte/icons/copy';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import LoadError from '$lib/components/LoadError.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { AgentSettingsManager } from './agent-settings-manager.svelte';
	import { DEFAULT_SLOTS_PER_GPU, TRANSFER_CAP } from './agents';
	import { LoadState } from './agents-manager.svelte';
	import { trackUnsaved } from '$lib/settings/form/settings-form.svelte';
	import NumberField from '$lib/settings/ui/NumberField.svelte';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';

	const manager = new AgentSettingsManager(location.origin);
	trackUnsaved(manager);

	onMount(() => {
		void manager.load();
	});
</script>

<div class="grid gap-8">
	{#if manager.loadState === LoadState.LOADING}
		<Skeleton class="h-40 rounded-xl" />
		<Skeleton class="h-48 rounded-xl" />
	{:else if manager.loadState === LoadState.ERROR}
		<LoadError what="agent settings" detail={manager.error} onRetry={() => manager.load()} />
	{:else}
		<SettingsGroup id="agent-secret" title="Shared secret">
			{#snippet action()}
				{#if manager.secret.configured}
					<Button variant="outline" size="sm" onclick={() => manager.copySecret()}>
						<Copy />
						Copy
					</Button>
				{/if}
			{/snippet}
			<div class="grid gap-2 px-4 py-4 sm:px-5">
				{#if manager.secret.configured}
					<code class="font-mono text-sm break-all">{manager.secret.masked}</code>
				{:else}
					<p class="flex items-center gap-2 text-sm text-destructive">
						<TriangleAlert class="size-4 shrink-0" />
						MAGPIE_AGENT_SECRET is not set, so the server refuses every agent.
					</p>
				{/if}
				<p class="type-meta">
					To rotate it, change <code class="font-mono">MAGPIE_AGENT_SECRET</code> and restart the server.
				</p>
			</div>
		</SettingsGroup>

		<SettingsGroup id="add-agent" title="Add an agent">
			{#snippet action()}
				<Button variant="outline" size="sm" onclick={() => manager.copyDockerRun()}>
					<Copy />
					Copy
				</Button>
			{/snippet}
			<pre class="overflow-x-auto px-4 py-4 font-mono text-xs sm:px-5">{manager.dockerRun}</pre>
			<p class="type-meta px-4 py-3 sm:px-5">
				Keep <code class="font-mono">--gpus</code> for NVIDIA and
				<code class="font-mono">--device /dev/dri</code> for Intel or AMD.
			</p>
		</SettingsGroup>

		<SettingsGroup title="Limits">
			<SettingRow
				id="transfer-cap"
				inline
				label="Concurrent transfers"
				help="Source downloads plus uploads, for all agents."
			>
				<NumberField
					id="transfer-cap"
					min={TRANSFER_CAP.MIN}
					max={TRANSFER_CAP.MAX}
					invalid={!manager.transferCapValid}
					bind:value={manager.transferCap}
				/>
			</SettingRow>
			<SettingRow id="default-slots" inline label="Default jobs per GPU">
				{#snippet help()}
					Each agent can have its own number in <a class="underline" href={AGENTS_PATH}
						>Activity → Agents</a
					>.
				{/snippet}
				<NumberField
					id="default-slots"
					min={DEFAULT_SLOTS_PER_GPU.MIN}
					max={DEFAULT_SLOTS_PER_GPU.MAX}
					invalid={!manager.defaultSlotsValid}
					bind:value={manager.defaultSlotsPerGpu}
				/>
			</SettingRow>
		</SettingsGroup>
	{/if}
</div>
