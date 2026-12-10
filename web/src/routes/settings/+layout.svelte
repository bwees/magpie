<script lang="ts">
	import type { Snippet } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import SaveBar from '$lib/settings/form/SaveBar.svelte';
	import { SettingsFormManager, setSettingsForm } from '$lib/settings/form/settings-form.svelte';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import { Input } from '$lib/components/ui/input';
	import * as Select from '$lib/components/ui/select';
	import { getSession } from '$lib/session/session.svelte';
	import {
		filterSections,
		sectionFor,
		sectionGroups,
		sectionsFor,
		settingsPath,
		showsSectionNav
	} from '$lib/settings/sections';
	import { cn } from '$lib/utils';

	let { children }: { children: Snippet } = $props();

	const SETTINGS_TITLE = 'Settings';

	const session = getSession();
	let query = $state('');
	const available = $derived(sectionsFor(session.isAdmin));
	const sections = $derived(filterSections(query, available));
	const groups = $derived(sectionGroups(sections));
	const showsNav = $derived(showsSectionNav(available));
	const current = $derived(sectionFor(page.url.pathname));

	const form = setSettingsForm(new SettingsFormManager());
	const unsavedCount = $derived(form.dirtyCount);

	beforeNavigate((navigation) => {
		if (form.intercept(navigation.to?.url, navigation.type === 'leave')) navigation.cancel();
	});

	function leave() {
		const target = form.leave();
		if (target) void goto(target);
	}
</script>

<svelte:head>
	<title>{current?.label ?? SETTINGS_TITLE} · Settings · Magpie</title>
</svelte:head>

<div class="flex flex-col gap-4 lg:flex-row lg:gap-10">
	{#if showsNav}
		<nav aria-label="Settings sections" class="lg:w-52 lg:shrink-0">
			<div class="lg:hidden">
				<Select.Root
					type="single"
					value={current?.section}
					onValueChange={(section) => {
						const spec = available.find((s) => s.section === section);
						if (spec) goto(settingsPath(spec.section));
					}}
				>
					<Select.Trigger class="w-full" aria-label="Settings section">
						{current?.label ?? 'Choose a section'}
					</Select.Trigger>
					<Select.Content>
						{#each sectionGroups(available) as entry (entry.group)}
							<Select.Group>
								<Select.GroupHeading>{entry.group}</Select.GroupHeading>
								{#each entry.sections as spec (spec.section)}
									<Select.Item value={spec.section} label={spec.label} />
								{/each}
							</Select.Group>
						{/each}
					</Select.Content>
				</Select.Root>
			</div>
			<div class="hidden lg:grid lg:gap-5">
				<Input
					type="search"
					bind:value={query}
					placeholder="Search settings…"
					aria-label="Search settings"
					class="h-8"
				/>
				{#each groups as entry (entry.group)}
					<div class="grid gap-0.5">
						<p class="px-3 pb-1 text-xs font-medium text-muted-foreground">{entry.group}</p>
						{#each entry.sections as spec (spec.section)}
							<a
								href={settingsPath(spec.section)}
								aria-current={current?.section === spec.section ? 'page' : undefined}
								class={cn(
									'block rounded-md px-3 py-1.5 text-sm text-muted-foreground hover:bg-muted hover:text-foreground',
									current?.section === spec.section && 'bg-muted font-medium text-foreground'
								)}
							>
								{spec.label}
							</a>
						{/each}
					</div>
				{:else}
					<p class="px-3 py-1.5 text-sm text-muted-foreground">No matching settings.</p>
				{/each}
			</div>
		</nav>
	{/if}

	<div class="max-w-3xl min-w-0 flex-1">
		{#if current}
			<header class="mb-6 grid gap-1">
				<h1 class="type-page-title">{current.label}</h1>
				<p class="type-meta">{current.intro}</p>
			</header>
		{:else}
			<PageHeader title={SETTINGS_TITLE} />
		{/if}
		{@render children()}
		<SaveBar {form} />
	</div>
</div>

<ConfirmDialog
	open={form.pendingLeave !== undefined}
	title="Leave without saving?"
	effect="{unsavedCount} unsaved {unsavedCount === 1
		? 'setting is'
		: 'settings are'} lost if you leave this page."
	confirmLabel="Discard and leave"
	cancelLabel="Stay on this page"
	onConfirm={leave}
	onCancel={() => form.stay()}
/>
