<script lang="ts">
	import { onMount } from 'svelte';
	import { AboutPage } from '$lib/about/about.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';

	const page = new AboutPage();

	onMount(() => {
		void page.load();
	});
</script>

<svelte:head>
	<title>About · Magpie</title>
</svelte:head>

<div class="mx-auto flex max-w-xl flex-col gap-6">
	<section class="grid gap-1">
		<h2 class="text-lg font-semibold">Magpie</h2>
		<p class="text-sm text-muted-foreground">
			Finds, downloads, organises, subtitles and transcodes movies and TV for Jellyfin.
		</p>
		{#if page.facts.length > 0}
			<p class="type-meta tabular-nums" aria-label="Version">{page.facts.join(' · ')}</p>
		{/if}
	</section>

	<section class="flex flex-col gap-3 rounded-xl border p-5" aria-label="Metadata attribution">
		<h3 class="text-sm font-semibold">Metadata and images</h3>
		{#if page.error}
			<p class="text-sm text-muted-foreground" role="alert">
				{page.error}
				<Button variant="link" size="xs" class="h-auto p-0" onclick={() => page.load()}
					>Retry</Button
				>
			</p>
		{:else if !page.attribution}
			<Skeleton class="h-6 w-48" />
			<Skeleton class="h-4 w-full" />
		{:else}
			<a href={page.attribution.link} target="_blank" rel="noopener noreferrer" class="w-fit">
				<img src={page.attribution.logoUrl} alt="TMDB" class="h-5" />
			</a>
			<p class="text-sm text-muted-foreground">{page.attribution.notice}</p>
		{/if}
	</section>
</div>
