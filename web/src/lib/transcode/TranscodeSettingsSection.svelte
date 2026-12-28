<script lang="ts">
	import { onMount } from 'svelte';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import Lock from '@lucide/svelte/icons/lock';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import LoadError from '$lib/components/LoadError.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import * as Collapsible from '$lib/components/ui/collapsible';
	import { Input } from '$lib/components/ui/input';
	import * as Select from '$lib/components/ui/select';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { Switch } from '$lib/components/ui/switch';
	import { LoadStatus } from '$lib/load-status';
	import { trackUnsaved } from '$lib/settings/form/settings-form.svelte';
	import NumberField from '$lib/settings/ui/NumberField.svelte';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import { TranscodeSettingsManager } from './transcode-settings-manager.svelte';
	import {
		BITRATE_CAP_MBPS,
		LOW_BITRATE_PCT,
		MIN_SAVING_PCT,
		PRESET_LABELS,
		Preset,
		RESOLUTION_LABELS,
		ResolutionClass,
		SKIP_LABELS,
		SkipReason,
		TARGET_HINTS,
		TARGET_LABELS,
		TargetCodec
	} from './transcode-settings';

	const SKELETON_CARDS = 3;
	const manager = new TranscodeSettingsManager();
	trackUnsaved(manager);

	onMount(() => {
		void manager.load();
	});

	const skipped = $derived(
		Object.values(SkipReason).filter((reason) => (manager.backlog.skipped[reason] ?? 0) > 0)
	);
</script>

<div class="grid gap-8">
	{#if manager.status === LoadStatus.LOADING}
		{#each { length: SKELETON_CARDS }, i (i)}
			<Skeleton class="h-40 rounded-xl" />
		{/each}
	{:else if manager.status === LoadStatus.ERROR}
		<LoadError what="transcode settings" detail={manager.error} onRetry={() => manager.load()} />
	{:else}
		<SettingsGroup title="Target">
			<SettingRow
				id="transcode-enabled"
				label="Transcode files"
				help="Files are transcoded once they meet their quality cutoff. Off holds the queue; running jobs finish."
				inline
			>
				<Switch id="transcode-enabled" bind:checked={manager.enabled} />
			</SettingRow>
			<SettingRow
				id="transcode-target"
				label="Target"
				help={TARGET_HINTS[manager.targetCodec as TargetCodec]}
			>
				<Select.Root type="single" bind:value={manager.targetCodec}>
					<Select.Trigger id="transcode-target" class="w-full sm:w-56">
						{TARGET_LABELS[manager.targetCodec as TargetCodec] ?? manager.targetCodec}
					</Select.Trigger>
					<Select.Content>
						{#each Object.values(TargetCodec) as codec (codec)}
							<Select.Item value={codec} label={TARGET_LABELS[codec]} />
						{/each}
					</Select.Content>
				</Select.Root>
			</SettingRow>
			<SettingRow
				id="transcode-preset"
				label="Quality preset"
				help="Archive keeps the most detail. Small saves the most space."
			>
				<Select.Root type="single" bind:value={manager.preset}>
					<Select.Trigger id="transcode-preset" class="w-full sm:w-56">
						{PRESET_LABELS[manager.preset as Preset] ?? manager.preset}
					</Select.Trigger>
					<Select.Content>
						{#each Object.values(Preset) as preset (preset)}
							<Select.Item value={preset} label={PRESET_LABELS[preset]} />
						{/each}
					</Select.Content>
				</Select.Root>
			</SettingRow>
			<Collapsible.Root bind:open={manager.advancedOpen}>
				<SettingRow
					id="encoder-quality"
					label="Encoder quality"
					help="Correct the calibrated value for a GPU that looks worse than the others."
					inline
				>
					<Collapsible.Trigger id="encoder-quality">
						{#snippet child({ props })}
							<Button {...props} variant="ghost" size="sm">
								Advanced
								<ChevronDown class={manager.advancedOpen ? 'rotate-180' : ''} />
							</Button>
						{/snippet}
					</Collapsible.Trigger>
				</SettingRow>
				<Collapsible.Content class="divide-y border-t bg-muted/30">
					{#each manager.encoders as encoder (encoder.encoder)}
						<SettingRow
							id="override-{encoder.encoder}"
							label={encoder.encoder}
							help="{encoder.qualityArg} {encoder.min}–{encoder.max}, lower is better"
							inline
						>
							<Input
								id="override-{encoder.encoder}"
								type="number"
								class="w-36 text-right"
								min={encoder.min}
								max={encoder.max}
								placeholder={`${manager.calibrated(encoder) ?? ''}`}
								bind:value={manager.overrides[encoder.encoder]}
								aria-invalid={!manager.overrideValid(encoder)}
							/>
						</SettingRow>
					{/each}
				</Collapsible.Content>
			</Collapsible.Root>
		</SettingsGroup>

		<SettingsGroup
			id="max-bitrate"
			title="Max bitrate"
			description="A file over the cap for its resolution is transcoded, also when it is in the target codec."
		>
			{#each Object.values(ResolutionClass) as resolution (resolution)}
				<SettingRow id="cap-{resolution}" label={RESOLUTION_LABELS[resolution]} inline>
					<NumberField
						id="cap-{resolution}"
						unit="Mbps"
						min={BITRATE_CAP_MBPS.MIN}
						max={BITRATE_CAP_MBPS.MAX}
						invalid={!manager.capValid(resolution)}
						bind:value={manager.caps[resolution]}
					/>
				</SettingRow>
			{/each}
		</SettingsGroup>

		<SettingsGroup title="Skip rules">
			<SettingRow
				id="skip-already-target"
				label="Skip files already in the target codec"
				help="Only files under their bitrate cap."
				inline
			>
				<Switch id="skip-already-target" bind:checked={manager.skipAlreadyTarget} />
			</SettingRow>
			<SettingRow
				id="skip-low-bitrate"
				label="Skip sources with a low bitrate"
				help="Other codecs below a share of their resolution cap."
				inline
			>
				<Switch id="skip-low-bitrate" bind:checked={manager.skipLowBitrate} />
			</SettingRow>
			<SettingRow
				id="low-bitrate-pct"
				inline
				label="Low bitrate means below"
				help="Percent of the cap."
			>
				<NumberField
					id="low-bitrate-pct"
					unit="%"
					min={LOW_BITRATE_PCT.MIN}
					max={LOW_BITRATE_PCT.MAX}
					invalid={!manager.lowBitrateValid}
					disabled={!manager.skipLowBitrate}
					bind:value={manager.lowBitratePct}
				/>
			</SettingRow>
			<SettingRow
				id="min-saving-pct"
				inline
				label="Minimum saving"
				help="Keep the original unless the result is this much smaller."
			>
				<NumberField
					id="min-saving-pct"
					unit="%"
					min={MIN_SAVING_PCT.MIN}
					max={MIN_SAVING_PCT.MAX}
					invalid={!manager.minSavingValid}
					bind:value={manager.minSavingPct}
				/>
			</SettingRow>
			<SettingRow
				label="Dolby Vision and HDR10+"
				help="Always kept as they are; no GPU encoder writes their dynamic metadata. HDR10 is transcoded with its metadata."
				inline
			>
				<Badge variant="secondary"><Lock />Skipped</Badge>
			</SettingRow>
		</SettingsGroup>

		<SettingsGroup
			id="backlog"
			title="Backlog"
			description="Library files run only on agent slots that downloads don't need."
		>
			{#snippet action()}
				<Button
					variant="outline"
					size="sm"
					disabled={manager.sweeping}
					onclick={() => manager.rescan()}
				>
					<RefreshCw />
					Re-scan library
				</Button>
			{/snippet}
			<SettingRow label="Queued from the backlog" inline>
				<span class="text-sm tabular-nums">{manager.backlog.backlog}</span>
			</SettingRow>
			<SettingRow label="Not transcoded yet" inline>
				<span class="text-sm tabular-nums">{manager.backlog.eligible}</span>
			</SettingRow>
			{#if skipped.length > 0}
				<div class="flex flex-wrap gap-2 px-4 py-4 sm:px-5" aria-label="Skipped files">
					{#each skipped as reason (reason)}
						<Badge variant="outline" class="tabular-nums">
							{SKIP_LABELS[reason]} · {manager.backlog.skipped[reason]}
						</Badge>
					{/each}
				</div>
			{/if}
		</SettingsGroup>
	{/if}
</div>
