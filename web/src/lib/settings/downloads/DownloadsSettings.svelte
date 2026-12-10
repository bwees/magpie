<script lang="ts">
	import { onMount } from 'svelte';
	import Plus from '@lucide/svelte/icons/plus';
	import X from '@lucide/svelte/icons/x';
	import LoadState from '$lib/components/LoadState.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Switch } from '$lib/components/ui/switch';
	import { StatusTone, TONE_TEXT } from '$lib/components/status';
	import { trackUnsaved } from '$lib/settings/form/settings-form.svelte';
	import NumberField from '$lib/settings/ui/NumberField.svelte';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import { LIMITS, REGEX_PREFIX, STALLED_LIMIT_STEP_HOURS } from './download-options';
	import { DownloadOptionsManager } from './download-options-manager.svelte';
	import SearchOnAddRow from './SearchOnAddRow.svelte';
	import SeedingModeSelect from './SeedingModeSelect.svelte';

	const INDEXERS_PATH = '/settings/indexers';

	const manager = new DownloadOptionsManager();
	trackUnsaved(manager);

	onMount(() => {
		void manager.load();
	});
</script>

<div class="grid gap-8">
	<p class="type-meta">What Magpie checks before a download, and what it does after.</p>

	<LoadState
		block={{ status: manager.status, error: manager.error, empty: false }}
		what="the download settings"
		empty=""
		onRetry={() => manager.load()}
	>
		{#if manager.saved}
			<SettingsGroup title="Before a download">
				<SettingRow
					id="blocked-files"
					label="Reject blocked files"
					help="Magpie reads each torrent's file list first. A match rejects the release for good."
					inline
				>
					<Switch
						id="blocked-files"
						checked={manager.saved.blockedFilesEnabled}
						disabled={manager.saving}
						onCheckedChange={(checked) => manager.setEnabled(checked)}
					/>
					{#snippet below()}
						<div class="grid gap-3 rounded-lg bg-muted/40 p-3">
							{#if manager.saved?.blockedPatterns.length === 0}
								<p class="type-meta">No patterns. Every file passes the check.</p>
							{:else}
								<ul class="flex flex-wrap gap-1.5" aria-label="Blocked file patterns">
									{#each manager.saved?.blockedPatterns ?? [] as pattern (pattern)}
										<li
											class={[
												'flex items-center gap-1 rounded-md border py-0.5 pr-0.5 pl-2 font-mono text-xs',
												!manager.saved?.blockedFilesEnabled && 'opacity-50'
											]}
										>
											{pattern}
											<button
												type="button"
												class="rounded p-0.5 text-muted-foreground hover:bg-muted hover:text-foreground"
												aria-label={`Remove ${pattern}`}
												title={`Remove ${pattern}`}
												disabled={manager.saving}
												onclick={() => manager.removePattern(pattern)}
											>
												<X class="size-3" />
											</button>
										</li>
									{/each}
								</ul>
							{/if}
							<form
								class="flex flex-col gap-1.5"
								onsubmit={(event) => {
									event.preventDefault();
									manager.addPattern();
								}}
							>
								<div class="flex gap-2">
									<Input
										class="max-w-xs font-mono"
										placeholder="*.exe or regex:^setup\."
										aria-label="New blocked pattern"
										aria-invalid={manager.patternError ? true : undefined}
										bind:value={manager.newPattern}
									/>
									<Button type="submit" size="sm" variant="outline" disabled={manager.saving}>
										<Plus />Add
									</Button>
								</div>
								{#if manager.patternError}
									<span class="text-sm text-destructive" role="alert">{manager.patternError}</span>
								{/if}
								<p class="type-meta">
									Patterns match file names and ignore case. Start a regular expression with
									<code class="font-mono">{REGEX_PREFIX}</code>.
								</p>
							</form>
						</div>
					{/snippet}
				</SettingRow>
				<SearchOnAddRow />
			</SettingsGroup>

			<SettingsGroup title="Seeding">
				<SettingRow id="seeding-mode" label="After download">
					<SeedingModeSelect {manager} id="seeding-mode" />
				</SettingRow>
				<SettingRow
					id="seed-ratio"
					label="Ratio goal"
					help="Stop seeding when the upload reaches this many times the download size. 0 stops at once and removes the download data."
				>
					<NumberField
						id="seed-ratio"
						step={LIMITS.SEED_RATIO.STEP}
						min={LIMITS.SEED_RATIO.MIN}
						max={LIMITS.SEED_RATIO.MAX}
						invalid={manager.seedingGoalError !== undefined}
						bind:value={manager.seedingGoal.seedRatio}
					/>
				</SettingRow>
				<SettingRow id="seed-days" label="Time goal">
					{#snippet help()}
						Stop seeding after this many days. 0 stops at once. Magpie stops at the first goal it
						meets. An indexer can set its own goal in <a class="underline" href={INDEXERS_PATH}
							>Indexers</a
						>.
					{/snippet}
					<NumberField
						id="seed-days"
						unit="days"
						min={LIMITS.SEED_DAYS.MIN}
						max={LIMITS.SEED_DAYS.MAX}
						invalid={manager.seedingGoalError !== undefined}
						bind:value={manager.seedingGoal.seedDays}
					/>
					{#snippet below()}
						{#if manager.seedingGoalError}
							<p class="text-sm text-destructive" role="alert">{manager.seedingGoalError}</p>
						{:else if manager.zeroGoalWarning}
							<p class={['text-sm', TONE_TEXT[StatusTone.WAITING]]} role="status">
								{manager.zeroGoalWarning}
							</p>
						{/if}
					{/snippet}
				</SettingRow>
			</SettingsGroup>

			<SettingsGroup
				title="Stuck downloads"
				description="A release that hits a limit is removed and blocked for 24 hours. Magpie then grabs the next best release."
			>
				<SettingRow
					id="metadata-timeout"
					label="Magnet timeout"
					help="How long a magnet link can wait for its file list."
				>
					<NumberField
						id="metadata-timeout"
						unit="min"
						min={LIMITS.METADATA_TIMEOUT_MINUTES.MIN}
						max={LIMITS.METADATA_TIMEOUT_MINUTES.MAX}
						invalid={manager.timeoutsError !== undefined}
						bind:value={manager.timeouts.metadataTimeoutMinutes}
					/>
				</SettingRow>
				<SettingRow
					id="stalled-limit"
					label="Stalled limit"
					help="How long a download can make no progress."
				>
					<NumberField
						id="stalled-limit"
						unit="hours"
						step={STALLED_LIMIT_STEP_HOURS}
						min={LIMITS.STALLED_LIMIT_HOURS.MIN}
						max={LIMITS.STALLED_LIMIT_HOURS.MAX}
						invalid={manager.timeoutsError !== undefined}
						bind:value={manager.timeouts.stalledLimitHours}
					/>
					{#snippet below()}
						{#if manager.timeoutsError}
							<p class="text-sm text-destructive" role="alert">{manager.timeoutsError}</p>
						{/if}
					{/snippet}
				</SettingRow>
			</SettingsGroup>
		{/if}
	</LoadState>
</div>
