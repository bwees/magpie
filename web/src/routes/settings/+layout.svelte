<script lang="ts">
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Input } from '$lib/components/ui/input';
	import * as Select from '$lib/components/ui/select';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import { Separator } from '$lib/components/ui/separator';
	import { getSession } from '$lib/session/session.svelte';
	import { filterSections, sectionFor, sectionsFor, settingsPath } from '$lib/settings/sections';
	import { cn } from '$lib/utils';

	let { children }: { children: Snippet } = $props();

	const SETTINGS_TITLE = 'Settings';

	const session = getSession();
	let query = $state('');
	const sections = $derived(filterSections(query, sectionsFor(session.isAdmin)));
	const current = $derived(sectionFor(page.url.pathname));
</script>

<svelte:head>
	<title>{current?.label ?? 'Settings'} · Settings · Magpie</title>
</svelte:head>

<PageHeader title={session.isAdmin ? SETTINGS_TITLE : (current?.label ?? SETTINGS_TITLE)} />

<div class="flex flex-col gap-4 lg:flex-row lg:gap-8">
	{#if session.isAdmin}
		<nav aria-label="Settings sections" class="lg:w-52 lg:shrink-0">
			<Input
				type="search"
				bind:value={query}
				placeholder="Search settings…"
				aria-label="Search settings"
				class="mb-3 h-8"
			/>
			<div class="lg:hidden">
				<Select.Root
					type="single"
					value={current?.section}
					onValueChange={(section) => {
						const spec = sections.find((s) => s.section === section);
						if (spec) goto(settingsPath(spec.section));
					}}
				>
					<Select.Trigger class="w-full" aria-label="Settings section">
						{current?.label ?? 'Choose a section'}
					</Select.Trigger>
					<Select.Content>
						{#each sections as spec (spec.section)}
							<Select.Item value={spec.section} label={spec.label} />
						{/each}
					</Select.Content>
				</Select.Root>
			</div>
			<ul class="hidden lg:grid lg:gap-0.5">
				{#each sections as spec (spec.section)}
					<li>
						<a
							href={settingsPath(spec.section)}
							aria-current={current?.section === spec.section ? 'page' : undefined}
							class={cn(
								'block rounded-md px-3 py-1.5 text-sm hover:bg-muted',
								current?.section === spec.section && 'bg-muted font-medium'
							)}
						>
							{spec.label}
						</a>
					</li>
				{:else}
					<li class="px-3 py-1.5 text-sm text-muted-foreground">No matching settings.</li>
				{/each}
			</ul>
		</nav>
	{/if}

	<div class="max-w-3xl min-w-0 flex-1">
		{#if current && session.isAdmin}
			<h2 class="hidden text-xl font-semibold lg:block">{current.label}</h2>
			<Separator class="my-4 hidden lg:block" />
		{/if}
		{@render children()}
	</div>
</div>
