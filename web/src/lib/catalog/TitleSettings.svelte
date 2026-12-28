<script lang="ts">
	import { untrack } from 'svelte';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as Select from '$lib/components/ui/select';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { Switch } from '$lib/components/ui/switch';
	import { LoadStatus } from '$lib/load-status';
	import ProfileSelect from '$lib/settings/quality/ProfileSelect.svelte';
	import { TitleExclusion } from '$lib/transcode/title-exclusion.svelte';
	import SettingsGroup from './SettingsGroup.svelte';
	import WantedLanguagesEditor from './WantedLanguagesEditor.svelte';
	import { goto } from '$app/navigation';
	import { Route } from '$lib/navigation/nav';
	import { getSession } from '$lib/session/session.svelte';
	import type { TitlePage } from './title-page.svelte';
	import { RemovalKind, TitleRemoval } from './title-removal.svelte';
	import {
		AIRED_ORDER,
		EPISODE_GROUP_TYPE_LABELS,
		EpisodeOrder,
		LanguageOverride,
		LanguageSource
	} from './title-settings.svelte';

	let {
		page,
		onRemoved,
		onUpgradesChanged
	}: { page: TitlePage; onRemoved: () => void; onUpgradesChanged: () => void } = $props();

	async function setAllowUpgrades(allowed: boolean) {
		if (await page.setAllowUpgrades(allowed)) {
			onUpgradesChanged();
		}
	}

	const order = $derived(new EpisodeOrder(page));
	const languages = $derived(new LanguageOverride(page));
	const exclusion = $derived(new TitleExclusion(page.id));

	const LANGUAGE_SOURCE_LABELS: Record<LanguageSource, string> = {
		[LanguageSource.GLOBAL]: 'Use the global list',
		[LanguageSource.CUSTOM]: 'Custom list for this title'
	};

	$effect(() => {
		const [currentOrder, currentLanguages, currentExclusion] = [order, languages, exclusion];
		untrack(() => {
			if (page.isSeries) currentOrder.load();
			currentLanguages.load();
			currentExclusion.load();
		});
	});

	// svelte-ignore state_referenced_locally
	const removal = new TitleRemoval(page.id, getSession().user?.id ?? '');
	const dialog = $derived(removal.dialog(page.title?.name ?? ''));

	async function confirmRemove() {
		if (removal.kind === RemovalKind.NOT_OWNED) {
			await goto(Route.STORAGE);
			return;
		}
		if (await removal.remove(page.title?.name ?? 'Title')) {
			onRemoved();
		}
	}
</script>

{#snippet switchRow(
	id: string,
	label: string,
	hint: string,
	checked: boolean,
	onCheckedChange: (checked: boolean) => void
)}
	<div class="flex items-center justify-between gap-4">
		<div>
			<label for={id} class="text-sm font-medium">{label}</label>
			<p class="text-xs text-muted-foreground">{hint}</p>
		</div>
		<Switch {id} {checked} {onCheckedChange} />
	</div>
{/snippet}

{#if page.title}
	<div class="grid max-w-3xl gap-6">
		<div class="divide-y rounded-xl border bg-card">
			<SettingsGroup heading="Downloads">
				<div class="grid gap-1.5">
					<label for="title-profile" class="text-sm font-medium">Quality profile</label>
					<ProfileSelect
						id="title-profile"
						value={page.title.profileId}
						onChange={(profileId) => page.setProfile(profileId)}
					/>
				</div>
				{@render switchRow(
					'title-monitored',
					'Monitored',
					'Search automatically for missing files and upgrades',
					page.title.monitored,
					(checked) => page.setMonitored(checked)
				)}
				{@render switchRow(
					'title-allow-upgrades',
					'Always upgrade',
					'Keep upgrading this title when upgrades are off in Settings → Quality',
					page.title.allowUpgrades,
					setAllowUpgrades
				)}
				{#if page.isSeries}
					{@render switchRow(
						'title-future-seasons',
						'Monitor new seasons',
						'Seasons TMDB announces later start monitored',
						page.title.monitorFutureSeasons,
						(checked) => page.setMonitorFutureSeasons(checked)
					)}
				{/if}
			</SettingsGroup>

			{#if page.isSeries}
				<SettingsGroup heading="Episodes">
					<div class="grid gap-2">
						<span id="episode-order-label" class="text-sm font-medium">Episode order</span>
						{#if order.status === LoadStatus.LOADING}
							<Skeleton class="h-9 w-full sm:w-80" />
						{:else if order.status === LoadStatus.ERROR}
							<div class="flex flex-wrap items-center gap-3">
								<p class="text-sm text-destructive">{order.error}</p>
								<Button size="sm" variant="outline" onclick={() => order.load()}>Retry</Button>
							</div>
						{:else}
							<Select.Root
								type="single"
								value={order.selected}
								onValueChange={(groupId) => order.select(groupId)}
								disabled={order.saving}
							>
								<Select.Trigger class="w-full sm:w-80" aria-labelledby="episode-order-label">
									{order.saving ? 'Renumbering…' : order.selectedLabel}
								</Select.Trigger>
								<Select.Content>
									<Select.Item value={AIRED_ORDER} label="Aired order (TMDB default)" />
									{#each order.groups as group (group.id)}
										<Select.Item value={group.id} label={group.name}>
											<span class="flex min-w-0 flex-col">
												<span class="truncate">{group.name}</span>
												<span class="text-xs text-muted-foreground">
													{EPISODE_GROUP_TYPE_LABELS[group.type] ?? group.type} · {group.episodeCount}
													episodes in {group.groupCount} seasons
												</span>
											</span>
										</Select.Item>
									{/each}
								</Select.Content>
							</Select.Root>
						{/if}
						<p class="text-xs text-muted-foreground">
							Magpie names episode files by this order. Pick the same episode group in the series'
							Jellyfin metadata settings, or Jellyfin will match the wrong episodes.
						</p>
					</div>
				</SettingsGroup>
			{/if}

			<SettingsGroup heading="Transcodes">
				<div class="flex items-center justify-between gap-4">
					<div>
						<label for="title-transcode-excluded" class="text-sm font-medium"
							>Exclude from transcoding</label
						>
						<p class="text-xs text-muted-foreground">
							{#if exclusion.status === LoadStatus.ERROR}
								<span class="text-destructive">{exclusion.error}</span>
							{:else}
								Keep this title's files as they are; queued transcodes are cancelled
							{/if}
						</p>
					</div>
					<Switch
						id="title-transcode-excluded"
						checked={exclusion.excluded}
						disabled={exclusion.status !== LoadStatus.READY || exclusion.saving}
						onCheckedChange={(checked) => exclusion.set(checked)}
					/>
				</div>
			</SettingsGroup>

			<SettingsGroup heading="Subtitles">
				<div class="grid gap-2">
					<span id="title-languages-label" class="text-sm font-medium">Subtitle languages</span>
					{#if languages.status === LoadStatus.LOADING}
						<Skeleton class="h-9 w-full sm:w-80" />
					{:else if languages.status === LoadStatus.ERROR}
						<div class="flex flex-wrap items-center gap-3">
							<p class="text-sm text-destructive">{languages.error}</p>
							<Button size="sm" variant="outline" onclick={() => languages.load()}>Retry</Button>
						</div>
					{:else}
						<Select.Root
							type="single"
							value={languages.source}
							onValueChange={(source) => languages.choose(source as LanguageSource)}
							disabled={languages.saving}
						>
							<Select.Trigger class="w-full sm:w-80" aria-labelledby="title-languages-label">
								{LANGUAGE_SOURCE_LABELS[languages.source]}
							</Select.Trigger>
							<Select.Content>
								{#each Object.values(LanguageSource) as source (source)}
									<Select.Item value={source} label={LANGUAGE_SOURCE_LABELS[source]} />
								{/each}
							</Select.Content>
						</Select.Root>
						{#if languages.source === LanguageSource.CUSTOM}
							<WantedLanguagesEditor list={languages.list} disabled={languages.saving} />
							{#if languages.unsaved}
								<div class="flex justify-end gap-2">
									<Button
										variant="ghost"
										disabled={languages.saving}
										onclick={() => languages.discard()}
									>
										Discard
									</Button>
									<Button disabled={languages.saving} onclick={() => languages.save()}>
										{languages.saving ? 'Saving…' : 'Save languages'}
									</Button>
								</div>
							{/if}
						{:else}
							<p class="text-xs text-muted-foreground">
								{languages.list.languages
									.map((entry) => languages.list.nameOf(entry.language))
									.join(', ')}
								· set in Settings → Languages & subtitles
							</p>
						{/if}
					{/if}
				</div>
			</SettingsGroup>
		</div>

		<section
			class="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-status-action/40 bg-status-action/5 p-4 md:p-5"
			aria-label="Danger zone"
		>
			<div>
				<h3 class="type-section">Danger zone</h3>
				<p class="type-meta">
					Remove this title from your library. Its files go when nobody else has it.
				</p>
			</div>
			<Button variant="destructive" onclick={() => removal.ask()}>
				<Trash2 />Remove title…
			</Button>
		</section>
	</div>

	<ConfirmDialog
		open={removal.confirming}
		title={dialog.title}
		effect={dialog.effect}
		confirmLabel={dialog.confirmLabel}
		destructive={removal.kind !== RemovalKind.NOT_OWNED}
		busy={removal.removing}
		onConfirm={confirmRemove}
		onCancel={() => removal.cancel()}
	/>
{/if}
