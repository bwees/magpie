<script lang="ts">
	import DetailPopover from '$lib/components/DetailPopover.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { StatusTone, TONE_DOT, TONE_SOFT } from '$lib/components/status';
	import type { ServiceHealthResponse } from '$lib/sdk';
	import { cn } from '$lib/utils';
	import { HealthStatus } from './services';

	let { health }: { health: ServiceHealthResponse } = $props();

	const LABELS: Record<HealthStatus, string> = {
		[HealthStatus.HEALTHY]: 'Connected',
		[HealthStatus.UNHEALTHY]: 'Unreachable',
		[HealthStatus.NOT_CONFIGURED]: 'Not set up',
		[HealthStatus.UNKNOWN]: 'Not tested'
	};

	const TONES: Record<HealthStatus, StatusTone> = {
		[HealthStatus.HEALTHY]: StatusTone.DONE,
		[HealthStatus.UNHEALTHY]: StatusTone.ACTION,
		[HealthStatus.NOT_CONFIGURED]: StatusTone.INFO,
		[HealthStatus.UNKNOWN]: StatusTone.INFO
	};

	const status = $derived(
		(health.status as HealthStatus) in LABELS
			? (health.status as HealthStatus)
			: HealthStatus.UNKNOWN
	);
	const tone = $derived(TONES[status]);
</script>

{#snippet badge()}
	<Badge class={cn('gap-1.5 border-transparent font-medium', TONE_SOFT[tone])} variant="outline">
		<span class={cn('size-1.5 rounded-full', TONE_DOT[tone])}></span>{LABELS[status]}
	</Badge>
{/snippet}

{#if status === HealthStatus.UNHEALTHY && health.error}
	<DetailPopover class="w-72" align="end">
		{#snippet trigger(props)}
			<button {...props} type="button" aria-label="{LABELS[status]}: {health.error}">
				{@render badge()}
			</button>
		{/snippet}
		<p class="type-meta break-words">{health.error}</p>
	</DetailPopover>
{:else}
	{@render badge()}
{/if}
