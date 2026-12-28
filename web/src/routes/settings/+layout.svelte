<script lang="ts">
	import type { Snippet } from 'svelte';
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import SaveBar from '$lib/settings/form/SaveBar.svelte';
	import { SettingsFormManager, setSettingsForm } from '$lib/settings/form/settings-form.svelte';
	import { getSession } from '$lib/session/session.svelte';
	import { revealSetting } from '$lib/settings/reveal-setting';
	import { sectionFor, sectionsFor, SETTINGS_BASE, settingsPath } from '$lib/settings/sections';
	import SettingsNav from '$lib/settings/SettingsNav.svelte';

	let { children }: { children: Snippet } = $props();

	const SETTINGS_TITLE = 'Settings';

	const session = getSession();
	const sections = $derived(
		sectionsFor({ admin: session.isAdmin, localAdmin: session.user?.localAdmin ?? false })
	);
	const current = $derived(sectionFor(page.url.pathname));
	const onSectionPage = $derived(
		current !== undefined && page.url.pathname === settingsPath(current.section)
	);

	const form = setSettingsForm(new SettingsFormManager());
	const unsavedCount = $derived(form.dirtyCount);

	$effect(() => revealSetting(page.url.hash.slice(1)));

	beforeNavigate((navigation) => {
		if (form.intercept(navigation.to?.url, navigation.type === 'leave')) navigation.cancel();
	});

	function leave() {
		const target = form.leave();
		if (target) void goto(target);
	}
</script>

<svelte:head>
	<title>{current ? `${current.label} · ` : ''}{SETTINGS_TITLE} · Magpie</title>
</svelte:head>

<div class="flex flex-col gap-4 lg:flex-row lg:gap-10">
	{#if !current}
		<h1 class="type-page-title lg:hidden">{SETTINGS_TITLE}</h1>
	{/if}
	<SettingsNav {sections} {current} />

	{#if current}
		<div class="max-w-3xl min-w-0 flex-1">
			{#if onSectionPage}
				<a
					href={SETTINGS_BASE}
					class="mb-2 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground lg:hidden"
				>
					<ChevronLeft class="size-4" aria-hidden="true" />
					{SETTINGS_TITLE}
				</a>
				<h1 class="type-page-title mb-6">{current.label}</h1>
			{/if}
			{@render children()}
			<SaveBar {form} />
		</div>
	{:else}
		{@render children()}
	{/if}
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
