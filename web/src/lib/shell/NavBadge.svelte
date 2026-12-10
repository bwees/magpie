<script lang="ts">
	import { TONE_DOT, TONE_SOFT } from '$lib/components/status';
	import { BADGE_STYLES, type BadgeSource } from '$lib/navigation/nav';
	import { cn } from '$lib/utils';

	/** A nav count in its status colour, or a dot for running work. label names it for screen readers. */
	let {
		source,
		count,
		label,
		class: className
	}: { source: BadgeSource; count: number; label: string; class?: string } = $props();

	const style = $derived(BADGE_STYLES[source]);
</script>

{#if count > 0}
	{#if style.dot}
		<span
			data-slot="nav-badge"
			class={cn('size-2 rounded-full', TONE_DOT[style.tone], className)}
			role="img"
			aria-label={label}
			title={label}
		></span>
	{:else}
		<span
			data-slot="nav-badge"
			class={cn(
				'min-w-5 rounded-full px-1.5 text-center text-xs leading-5 font-semibold tabular-nums',
				style.solid ? 'bg-status-action-solid text-white' : TONE_SOFT[style.tone],
				className
			)}
			aria-label={label}
			title={label}
		>
			{count}
		</span>
	{/if}
{/if}
