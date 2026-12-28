<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import { Input } from '$lib/components/ui/input';
	import { cn } from '$lib/utils';
	import {
		findSettings,
		sectionGroups,
		settingsPath,
		type SectionSpec,
		type SettingsHit
	} from './sections';

	/** The sidebar on desktop. On a phone it is the whole page until a section opens. */
	let { sections, current }: { sections: SectionSpec[]; current?: SectionSpec } = $props();

	const LIST_CLASS =
		'grid max-lg:divide-y max-lg:overflow-hidden max-lg:rounded-xl max-lg:bg-card max-lg:ring-1 max-lg:ring-foreground/10 lg:gap-0.5';
	const LINK_CLASS =
		'flex items-center gap-2.5 px-3 text-sm hover:bg-muted hover:text-foreground max-lg:min-h-12 max-lg:py-2 lg:rounded-md lg:py-1.5 lg:text-muted-foreground';

	let query = $state('');
	const hits = $derived(findSettings(query, sections));
</script>

{#snippet link({ href, label, section }: SettingsHit, detail?: string)}
	{@const active = !detail && section.section === current?.section}
	<a
		{href}
		aria-current={active ? 'page' : undefined}
		class={cn(LINK_CLASS, active && 'bg-muted font-medium lg:text-foreground')}
	>
		<section.icon class="size-4 shrink-0" aria-hidden="true" />
		<span class="min-w-0 flex-1">
			{label}
			{#if detail}
				<span class="block text-xs text-muted-foreground">{detail}</span>
			{/if}
		</span>
		<ChevronRight class="size-4 text-muted-foreground lg:hidden" aria-hidden="true" />
	</a>
{/snippet}

<nav
	aria-label="Settings sections"
	class={cn(
		'grid content-start gap-5 lg:sticky lg:top-19 lg:-m-1 lg:max-h-[calc(100svh-6rem)] lg:w-58 lg:shrink-0 lg:self-start lg:overflow-y-auto lg:p-1',
		current && 'max-lg:hidden'
	)}
>
	<Input
		type="search"
		bind:value={query}
		placeholder="Search settings…"
		aria-label="Search settings"
		class="lg:h-8"
	/>
	{#if query.trim() === ''}
		{#each sectionGroups(sections) as entry (entry.group)}
			<div class="grid gap-1">
				<p class="px-3 text-xs font-medium text-muted-foreground">{entry.group}</p>
				<div class={LIST_CLASS}>
					{#each entry.sections as spec (spec.section)}
						{@render link({ href: settingsPath(spec.section), label: spec.label, section: spec })}
					{/each}
				</div>
			</div>
		{/each}
	{:else if hits.length > 0}
		<div class={LIST_CLASS}>
			{#each hits as hit (hit.href)}
				{@render link(hit, hit.section.label)}
			{/each}
		</div>
	{:else}
		<p class="px-3 text-sm text-muted-foreground">No matching settings.</p>
	{/if}
</nav>
