<script lang="ts">
	import CircleAlert from '@lucide/svelte/icons/circle-alert';
	import { Button } from '$lib/components/ui/button';
	import { cn } from '$lib/utils';

	let {
		what,
		detail,
		onRetry,
		class: className
	}: {
		/** The thing that did not load, such as "downloads". */
		what: string;
		/** The reason, in full. */
		detail?: string;
		onRetry: () => void;
		class?: string;
	} = $props();

	const headline = $derived(`Could not load ${what}.`);
	const shownDetail = $derived(detail && detail !== headline ? detail : undefined);
</script>

<div
	data-slot="load-error"
	class={cn(
		'flex items-start gap-3 rounded-xl border border-status-action/30 bg-status-action/10 px-4 py-3',
		className
	)}
	role="alert"
>
	<CircleAlert class="mt-0.5 size-4 shrink-0 text-status-action" />
	<div class="min-w-0 flex-1">
		<p class="type-row">{headline}</p>
		{#if shownDetail}
			<p class="type-meta break-words">{shownDetail}</p>
		{/if}
	</div>
	<Button size="sm" variant="outline" class="shrink-0" onclick={onRetry}>Retry</Button>
</div>
