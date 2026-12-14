<script lang="ts">
	import Search from '@lucide/svelte/icons/search';
	import { Input } from '$lib/components/ui/input';
	import { SearchLayout } from './layout';
	import { SEARCH_SHORTCUT, isSearchShortcut } from './search-shortcut';
	import SearchResults from './SearchResults.svelte';
	import type { SearchRequests } from '$lib/requests/search-requests.svelte';
	import type { TitleSearch } from './title-search.svelte';

	let {
		search,
		requests,
		actionLabel,
		placeholder
	}: {
		search: TitleSearch;
		requests: SearchRequests;
		actionLabel: string;
		placeholder: string;
	} = $props();

	const ESCAPE_KEY = 'Escape';

	let root: HTMLElement | undefined = $state();
	let input: HTMLInputElement | null = $state(null);

	function closeOnOutsidePointer(event: PointerEvent) {
		if (search.open && root && !root.contains(event.target as Node)) {
			search.close();
		}
	}

	function onKeydown(event: KeyboardEvent) {
		if (search.open && event.key === ESCAPE_KEY) {
			search.close();
		} else if (isSearchShortcut(event)) {
			event.preventDefault();
			input?.focus();
		}
	}
</script>

<svelte:window onpointerdown={closeOnOutsidePointer} onkeydown={onKeydown} />

<div bind:this={root} class="relative w-full max-w-md">
	<Search
		class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
	/>
	<Input
		bind:ref={input}
		type="search"
		class="pr-9 pl-8"
		{placeholder}
		aria-label="Search titles"
		aria-keyshortcuts={SEARCH_SHORTCUT}
		aria-expanded={search.open}
		value={search.query}
		onfocus={() => search.show()}
		oninput={(event) => search.type(event.currentTarget.value)}
	/>
	<kbd
		class="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 rounded border px-1.5 font-mono text-xs text-muted-foreground"
		aria-hidden="true">{SEARCH_SHORTCUT}</kbd
	>
	{#if search.open}
		<div
			class="absolute top-11 left-1/2 z-50 -translate-x-1/2 max-h-[75vh] w-[36rem] max-w-[calc(100vw-2rem)] overflow-y-auto rounded-xl border bg-popover p-3 text-popover-foreground shadow-xl"
		>
			<SearchResults {search} {requests} {actionLabel} layout={SearchLayout.POPOVER} />
		</div>
	{/if}
</div>
