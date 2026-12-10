<script lang="ts">
	import type { Snippet } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import SaveBar from '$lib/settings/form/SaveBar.svelte';
	import { SettingsFormManager, setSettingsForm } from '$lib/settings/form/settings-form.svelte';
	import { Input } from '$lib/components/ui/input';
	import * as Select from '$lib/components/ui/select';
	import { Separator } from '$lib/components/ui/separator';
	import { getSession } from '$lib/session/session.svelte';
	import { filterSections, sectionFor, sectionsFor, settingsPath } from '$lib/settings/sections';
	import { cn } from '$lib/utils';

	let { children }: { children: Snippet } = $props();

	const session = getSession();
	let query = $state('');
	const sections = $derived(filterSections(query, sectionsFor(session.isAdmin)));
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
	<title>{current?.label ?? 'Settings'} · Settings · Magpie</title>
</svelte:head>

<div class="flex flex-col gap-4 lg:flex-row lg:gap-8">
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

	<div class="max-w-3xl min-w-0 flex-1">
		{#if current}
			<h2 class="hidden text-xl font-semibold lg:block">{current.label}</h2>
			<Separator class="my-4 hidden lg:block" />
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
