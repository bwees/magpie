<script lang="ts">
	import { onMount } from 'svelte';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import { toast } from 'svelte-sonner';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import * as Select from '$lib/components/ui/select';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { Switch } from '$lib/components/ui/switch';
	import { LoadStatus } from '$lib/load-status';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import PresetCards from './PresetCards.svelte';
	import ProfileMatrix from './ProfileMatrix.svelte';
	import { QualitySettingsManager } from './quality-manager.svelte';

	const SKELETON_CARDS = ['720', '1080', '2160'];

	const manager = new QualitySettingsManager((message) => toast.success(message));

	const profileName = (id: string | undefined) =>
		manager.profiles.find((profile) => profile.id === id)?.name ?? 'Pick a profile';

	onMount(() => {
		manager.load();
	});
</script>

<div class="grid gap-8">
	{#if manager.status === LoadStatus.LOADING}
		<div class="grid gap-3 sm:grid-cols-3">
			{#each SKELETON_CARDS as key (key)}
				<Skeleton class="h-44 w-full" />
			{/each}
		</div>
	{:else if manager.status === LoadStatus.ERROR}
		<LoadError what="quality settings" detail={manager.error} onRetry={() => manager.load()} />
	{:else if manager.settings}
		{@const settings = manager.settings}
		<section id="presets" class="grid scroll-mt-20 gap-3">
			<h2 class="type-section">Presets</h2>
			<PresetCards {manager} />
		</section>

		<SettingsGroup title="Rules">
			<SettingRow id="default-profile" label="Default profile">
				<Select.Root
					type="single"
					value={settings.defaultProfileId}
					disabled={manager.savingSettings}
					onValueChange={(value) => manager.makeDefault(value)}
				>
					<Select.Trigger id="default-profile" class="w-full sm:w-56">
						{profileName(settings.defaultProfileId)}
					</Select.Trigger>
					<Select.Content>
						{#each manager.profiles as profile (profile.id)}
							<Select.Item value={profile.id} label={profile.name} />
						{/each}
					</Select.Content>
				</Select.Root>
			</SettingRow>
			<SettingRow
				id="upgrades"
				label="Upgrades"
				help="Replace files with better releases. When off, only titles set to allow upgrades are upgraded."
				inline
			>
				<Switch
					id="upgrades"
					checked={settings.upgradesEnabled}
					disabled={manager.savingSettings}
					onCheckedChange={(checked) => manager.setUpgrades(checked)}
				/>
				{#snippet below()}
					{#if manager.settingsError}
						<p class="text-sm text-destructive" role="alert">{manager.settingsError}</p>
					{/if}
				{/snippet}
			</SettingRow>
			<SettingRow
				id="block-term"
				label="Block a term"
				help="Never grab a release with this text in its name. The term becomes a custom format."
			>
				<form
					class="flex gap-2"
					onsubmit={(event) => {
						event.preventDefault();
						manager.addBlockTerm();
					}}
				>
					<Input id="block-term" placeholder="HC.Subs" bind:value={manager.term} />
					<Button type="submit" variant="outline" disabled={manager.blocking}>Block</Button>
				</form>
				{#snippet below()}
					{#if manager.blockError}
						<p class="text-sm text-destructive" role="alert">{manager.blockError}</p>
					{/if}
				{/snippet}
			</SettingRow>
			<SettingRow id="trash-sync" label="TRaSH Guides sync">
				{#snippet help()}
					Daily ·
					{#if manager.trash?.lastSyncedAt}
						Synced <RelativeTime at={manager.trash.lastSyncedAt} />
					{:else}
						Never synced
					{/if}
					· your score changes are kept
				{/snippet}
				<div class="flex items-center gap-3">
					<Button
						size="sm"
						variant="outline"
						disabled={manager.syncing}
						onclick={() => manager.syncNow()}
					>
						<RefreshCw class={manager.syncing ? 'animate-spin' : ''} />
						{manager.syncing ? 'Syncing…' : 'Sync now'}
					</Button>
					<Switch
						id="trash-sync"
						checked={settings.trashSyncEnabled}
						disabled={manager.savingSettings}
						onCheckedChange={(checked) => manager.setTrashSync(checked)}
					/>
				</div>
				{#snippet below()}
					{#if manager.trashError}
						<p class="text-sm text-destructive" role="alert">{manager.trashError}</p>
					{/if}
				{/snippet}
			</SettingRow>
		</SettingsGroup>

		<SettingsGroup id="profiles" title="Profiles">
			<div class="grid min-w-0 gap-3 px-4 py-4 sm:px-5">
				<div class="flex flex-wrap gap-2">
					{#each manager.profiles as profile (profile.id)}
						<Button
							size="sm"
							variant={manager.editor?.profile.id === profile.id ? 'secondary' : 'outline'}
							onclick={() => manager.openProfile(profile.id)}
						>
							{profile.name}
							{#if profile.trashProfileId}<Badge variant="outline">TRaSH</Badge>{/if}
						</Button>
					{/each}
				</div>
				{#if manager.editorError}
					<p class="text-sm text-destructive" role="alert">{manager.editorError}</p>
				{/if}
				{#if manager.editorLoading}
					<Skeleton class="h-64 w-full" />
				{:else if manager.editor}
					{@const editor = manager.editor}
					{#key editor}
						<ProfileMatrix
							{editor}
							isDefault={editor.profile.id === manager.defaultProfileId}
							onDelete={() => manager.askRemoveProfile(editor.profile)}
						/>
					{/key}
				{/if}
			</div>
		</SettingsGroup>

		<SettingsGroup id="custom-formats" title="Custom formats">
			{#snippet action()}
				<Input
					class="h-8 max-w-48"
					placeholder="Filter formats…"
					aria-label="Filter custom formats"
					bind:value={manager.formatQuery}
				/>
			{/snippet}
			{#if manager.formats.length === 0}
				<p class="type-meta px-4 py-4 sm:px-5">
					No custom formats yet. Sync TRaSH Guides to get its formats, or block a term.
				</p>
			{:else}
				<div class="max-h-96 divide-y overflow-y-auto">
					{#each manager.filteredFormats as format (format.id)}
						{@const formatError = manager.formatErrors.get(format.id)}
						<div class="grid gap-1 px-4 py-2 text-sm sm:px-5">
							<div class="flex items-center gap-2">
								<span class="min-w-0 flex-1 truncate">{format.name}</span>
								{#if format.trashId}
									<Badge variant="outline">TRaSH</Badge>
								{/if}
								<span class="hidden text-xs text-muted-foreground sm:inline">
									{format.specs.length}
									{format.specs.length === 1 ? 'condition' : 'conditions'}
								</span>
								<Button
									size="sm"
									variant="ghost"
									class="text-destructive hover:text-destructive"
									aria-label="Delete {format.name}"
									onclick={() => manager.askRemoveFormat(format)}
								>
									Delete
								</Button>
							</div>
							{#if formatError}
								<p class="text-sm text-destructive" role="alert">{formatError}</p>
							{/if}
						</div>
					{/each}
				</div>
			{/if}
		</SettingsGroup>
	{/if}
</div>

<ConfirmDialog
	open={manager.pendingFormat !== undefined}
	title="Delete {manager.pendingFormat?.name}?"
	effect={manager.pendingFormat?.trashId
		? 'Magpie rescores every release and file without it. The next TRaSH Guides sync adds it back.'
		: 'Magpie rescores every release and file without it.'}
	confirmLabel="Delete format"
	onConfirm={() => manager.confirmRemoveFormat()}
	onCancel={() => manager.cancelRemoveFormat()}
/>

<ConfirmDialog
	open={manager.pendingProfile !== undefined}
	title="Delete the {manager.pendingProfile?.name} profile?"
	effect="Titles that use it move to the default profile, {profileName(manager.defaultProfileId)}."
	confirmLabel="Delete profile"
	onConfirm={() => manager.confirmRemoveProfile()}
	onCancel={() => manager.cancelRemoveProfile()}
/>
