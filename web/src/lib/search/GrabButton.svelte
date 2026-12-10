<script lang="ts">
	import Ban from '@lucide/svelte/icons/ban';
	import CircleCheck from '@lucide/svelte/icons/circle-check';
	import Download from '@lucide/svelte/icons/download';
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import { Button } from '$lib/components/ui/button';
	import type { ReleaseDecision } from '$lib/sdk';
	import { getSession } from '$lib/session/session.svelte';
	import { GrabState, isAccepted, type InteractiveSearch } from './interactive-search.svelte';

	let {
		search,
		release,
		iconOnly = false,
		class: className = ''
	}: {
		search: InteractiveSearch;
		release: ReleaseDecision;
		iconOnly?: boolean;
		class?: string;
	} = $props();

	const session = getSession();
	const grabState = $derived(search.grabState(release));
	const rejected = $derived(!isAccepted(release));
	const size = $derived(iconOnly ? 'icon' : 'lg');
	const label = $derived(rejected ? 'Override' : 'Grab');

	function grab(event: MouseEvent) {
		event.stopPropagation();
		search.grab(release);
	}
</script>

{#if grabState === GrabState.CHECKING}
	<Button {size} variant="outline" class={className} disabled aria-label="Checking">
		<LoaderCircle class="animate-spin" />{#if !iconOnly}Checking…{/if}
	</Button>
{:else if grabState === GrabState.DOWNLOADING}
	<Button
		{size}
		variant="outline"
		class={['border-primary/50 text-primary', className]}
		disabled
		aria-label="Downloading"
	>
		<CircleCheck />{#if !iconOnly}Downloading{/if}
	</Button>
{:else if grabState === GrabState.REJECTED}
	<Button
		{size}
		variant="outline"
		class={['border-destructive/50 text-destructive', className]}
		disabled
		aria-label="Rejected"
	>
		<Ban />{#if !iconOnly}Rejected{/if}
	</Button>
{:else if !rejected || session.isAdmin}
	<Button
		{size}
		variant={rejected ? 'outline' : 'default'}
		class={className}
		title={rejected ? 'Grab anyway (override)' : 'Grab'}
		aria-label={label}
		onclick={grab}
	>
		<Download />{#if !iconOnly}{label}{/if}
	</Button>
{/if}
