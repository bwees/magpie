<script lang="ts">
	import { onMount } from 'svelte';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { LoadStatus } from '$lib/load-status';
	import { trackUnsaved } from '$lib/settings/form/settings-form.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import WantedLanguagesEditor from './WantedLanguagesEditor.svelte';
	import { GlobalLanguages } from './wanted-languages.svelte';

	const languages = new GlobalLanguages();
	trackUnsaved(languages);

	onMount(() => {
		languages.load();
	});
</script>

<SettingsGroup
	id="wanted-languages"
	title="Wanted languages"
	description="Subtitles are found for these languages, and transcodes keep their audio and subtitle tracks plus the original language. Drag to reorder; the first is most wanted."
>
	<div class="px-4 py-4 sm:px-5">
		{#if languages.status === LoadStatus.LOADING}
			<Skeleton class="h-24 w-full" />
		{:else if languages.status === LoadStatus.ERROR}
			<div class="flex flex-wrap items-center gap-3">
				<p class="text-sm text-destructive">{languages.error}</p>
				<Button size="sm" variant="outline" onclick={() => languages.load()}>Retry</Button>
			</div>
		{:else}
			<WantedLanguagesEditor list={languages.list} disabled={languages.saving} />
		{/if}
	</div>
</SettingsGroup>
