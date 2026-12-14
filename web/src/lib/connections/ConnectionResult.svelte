<script lang="ts">
	import CircleX from '@lucide/svelte/icons/circle-x';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import type { ConnectionTest } from './connections-state.svelte';

	let { test, label }: { test: ConnectionTest | undefined; label: string } = $props();
</script>

{#if test && !test.passed}
	<div
		class="flex gap-3 rounded-lg bg-status-action/10 p-3 ring-1 ring-status-action/25"
		role="alert"
	>
		<CircleX class="mt-0.5 size-4 shrink-0 text-status-action" />
		<div class="grid min-w-0 gap-0.5">
			<p class="type-row text-status-action">Magpie can't reach {label}</p>
			<p class="text-sm break-words">{test.error}</p>
			<p class="type-meta">Tested <RelativeTime at={test.testedAt} /></p>
		</div>
	</div>
{/if}
