<script lang="ts">
	import { onMount } from 'svelte';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import LoadError from '$lib/components/LoadError.svelte';
	import * as Alert from '$lib/components/ui/alert';
	import * as Select from '$lib/components/ui/select';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { Switch } from '$lib/components/ui/switch';
	import { LoadStatus } from '$lib/load-status';
	import { trackUnsaved } from '$lib/settings/form/settings-form.svelte';
	import NumberField from '$lib/settings/ui/NumberField.svelte';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import QuotaBadge from './QuotaBadge.svelte';
	import { SubtitleSettings } from './subtitle-settings.svelte';
	import { LIMITS, WHISPER_MODELS } from './subtitles';

	const settings = new SubtitleSettings();
	trackUnsaved(settings);

	onMount(() => {
		void settings.load();
	});
</script>

{#if settings.status === LoadStatus.LOADING}
	<Skeleton class="h-48 w-full" aria-label="Loading subtitle settings" />
{:else if settings.status === LoadStatus.ERROR || !settings.draft}
	<LoadError what="the subtitle settings" detail={settings.error} onRetry={() => settings.load()} />
{:else}
	{#if settings.quota?.problem}
		<Alert.Root variant="destructive">
			<TriangleAlert />
			<Alert.Title>OpenSubtitles is paused</Alert.Title>
			<Alert.Description>{settings.quota.problem}</Alert.Description>
		</Alert.Root>
	{/if}

	<SettingsGroup title="Finding subtitles">
		{#snippet action()}
			{#if settings.quota}
				<QuotaBadge quota={settings.quota} />
			{/if}
		{/snippet}
		<SettingRow
			id="auto-sync"
			label="Auto-sync downloaded subtitles"
			help="Shifts each OpenSubtitles subtitle to line up with the speech."
			inline
		>
			<Switch id="auto-sync" bind:checked={settings.draft.autoSync} />
		</SettingRow>
		<SettingRow id="min-score-episode" inline label="Minimum score, episodes">
			<NumberField
				id="min-score-episode"
				unit="%"
				min={LIMITS.MIN_SCORE.MIN}
				max={LIMITS.MIN_SCORE.MAX}
				bind:value={settings.draft.minScoreEpisode}
			/>
		</SettingRow>
		<SettingRow id="min-score-movie" inline label="Minimum score, movies">
			<NumberField
				id="min-score-movie"
				unit="%"
				min={LIMITS.MIN_SCORE.MIN}
				max={LIMITS.MIN_SCORE.MAX}
				bind:value={settings.draft.minScoreMovie}
			/>
		</SettingRow>
		<SettingRow
			id="upgrade-window"
			inline
			label="Upgrade window"
			help="How long Magpie looks for a better subtitle when the match is not near-perfect."
		>
			<NumberField
				id="upgrade-window"
				unit="days"
				min={LIMITS.UPGRADE_WINDOW_DAYS.MIN}
				max={LIMITS.UPGRADE_WINDOW_DAYS.MAX}
				bind:value={settings.draft.upgradeWindowDays}
			/>
		</SettingRow>
		<SettingRow
			id="upgrade-check"
			inline
			label="Look for upgrades every"
			help="Missing languages use the same schedule for a week, then daily."
		>
			<NumberField
				id="upgrade-check"
				unit="hours"
				min={LIMITS.UPGRADE_CHECK_HOURS.MIN}
				max={LIMITS.UPGRADE_CHECK_HOURS.MAX}
				bind:value={settings.draft.upgradeCheckHours}
			/>
			{#snippet below()}
				{#if settings.draftError}
					<p class="text-sm text-destructive" role="alert">{settings.draftError}</p>
				{/if}
			{/snippet}
		</SettingRow>
	</SettingsGroup>

	<SettingsGroup title="Transcription">
		<SettingRow
			id="whisper"
			label="Transcribe when nothing is found"
			help="Original language only. Turn on once an agent passes the Whisper test."
			inline
		>
			<Switch id="whisper" bind:checked={settings.draft.whisperEnabled} />
		</SettingRow>
		<SettingRow id="whisper-model" label="Transcription model">
			<Select.Root
				type="single"
				bind:value={settings.draft.whisperModel}
				disabled={!settings.draft.whisperEnabled}
			>
				<Select.Trigger id="whisper-model" class="w-full sm:w-56">
					{settings.draft.whisperModel}
				</Select.Trigger>
				<Select.Content>
					{#each WHISPER_MODELS as model (model)}
						<Select.Item value={model} label={model} />
					{/each}
				</Select.Content>
			</Select.Root>
		</SettingRow>
	</SettingsGroup>
{/if}
