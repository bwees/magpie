<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import CirclePause from '@lucide/svelte/icons/circle-pause';
	import CirclePlay from '@lucide/svelte/icons/circle-play';
	import Cpu from '@lucide/svelte/icons/cpu';
	import Minus from '@lucide/svelte/icons/minus';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import X from '@lucide/svelte/icons/x';
	import DetailPopover from '$lib/components/DetailPopover.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { StatusTone, TONE_SOFT, TONE_TEXT } from '$lib/components/status';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import * as Select from '$lib/components/ui/select';
	import type { AgentResponse } from '$lib/sdk';
	import { formatSize } from '$lib/format';
	import { cn } from '$lib/utils';
	import {
		CARD_CAPABILITIES,
		CapabilityStatus,
		formatLinkSpeed,
		gpuSlotsLabel,
		slotRange,
		summarizeCapability,
		TRANSFER_MODE_LABELS,
		TransferMode
	} from './agents';
	import { agentStatus } from './agent-status';
	import type { AgentsManager } from './agents-manager.svelte';

	let { agent, manager }: { agent: AgentResponse; manager: AgentsManager } = $props();

	const DEFAULT_SLOTS = 'default';
	const NO_GPU = 'No GPU';

	const TEST_OUTCOMES: Record<CapabilityStatus, { text: string; tone: StatusTone }> = {
		[CapabilityStatus.PASSED]: { text: 'passed', tone: StatusTone.DONE },
		[CapabilityStatus.FAILED]: { text: 'failed', tone: StatusTone.ACTION },
		[CapabilityStatus.UNTESTED]: { text: 'no test yet', tone: StatusTone.INFO }
	};

	const busy = $derived(manager.busy.has(agent.id));
	const status = $derived(agentStatus(agent));
	const gpus = $derived(agent.devices.map((device) => device.name).join(', ') || NO_GPU);
	const slotsValue = $derived(
		agent.slotsOverride === null ? DEFAULT_SLOTS : String(agent.slotsOverride)
	);
	const slotsLabel = $derived(
		agent.slotsOverride === null ? 'Default slots' : `${agent.slotsOverride} per GPU`
	);

	function onSlots(value: string) {
		void manager.setSlots(agent, value === DEFAULT_SLOTS ? null : Number(value));
	}

	function deviceOutcome(device: AgentResponse['devices'][number], capability: string): string {
		const result = device.capabilities.find((test) => test.capability === capability);
		if (!result) return TEST_OUTCOMES[CapabilityStatus.UNTESTED].text;
		const outcome = TEST_OUTCOMES[result.ok ? CapabilityStatus.PASSED : CapabilityStatus.FAILED];
		return [outcome.text, result.error].filter(Boolean).join(' · ');
	}
</script>

<li class="min-w-0">
	<article class="overflow-hidden rounded-xl border bg-card">
		<header class="flex flex-wrap items-start justify-between gap-x-4 gap-y-3 p-4 sm:p-5">
			<div class="flex min-w-0 items-start gap-3">
				<div
					class="grid size-9 shrink-0 place-items-center rounded-lg border bg-muted/50 text-muted-foreground"
				>
					<Cpu class="size-4" aria-hidden="true" />
				</div>
				<div class="min-w-0">
					<div class="flex flex-wrap items-center gap-2">
						<h2 id="agent-{agent.id}" class="type-section break-words">{agent.hostname}</h2>
						<Badge variant="secondary" class={TONE_SOFT[status.tone]}>{status.label}</Badge>
					</div>
					<p class="type-meta mt-1">
						{gpus}
						{#if !agent.online}
							· Last seen <RelativeTime at={agent.lastSeenAt} />
						{/if}
					</p>
				</div>
			</div>
			<div class="grid gap-1 sm:justify-items-end">
				<Button
					variant="outline"
					size="sm"
					disabled={busy}
					onclick={() => manager.setDraining(agent, !agent.draining)}
				>
					{#if agent.draining}
						<CirclePlay />
						Resume jobs
					{:else}
						<CirclePause />
						Pause new jobs
					{/if}
				</Button>
				<p class="text-xs text-muted-foreground">Current jobs continue.</p>
			</div>
		</header>

		<section class="px-4 pb-4 sm:px-5" aria-label="Capacity of {agent.hostname}">
			<h3 class="mb-2 text-sm font-medium">Capacity</h3>
			<dl
				class="grid grid-cols-2 gap-x-3 gap-y-2 rounded-lg bg-muted/50 px-3 py-2.5 sm:grid-cols-4"
			>
				<div>
					<dt class="type-meta">Job slots</dt>
					<dd class="mt-0.5 text-sm font-semibold tabular-nums">{agent.usableSlots}</dd>
					{#if agent.devices.length > 0}
						<dd class="type-meta">{gpuSlotsLabel(agent)}</dd>
					{/if}
				</div>
				<div>
					<dt class="type-meta">Scratch free</dt>
					<dd class="mt-0.5 text-sm font-semibold tabular-nums">
						{formatSize(agent.scratchFreeBytes)}
					</dd>
				</div>
				<div>
					<dt class="type-meta">Link speed</dt>
					<dd class="mt-0.5 text-sm font-semibold tabular-nums">
						{formatLinkSpeed(agent.throughputBps)}
					</dd>
				</div>
				<div>
					<dt class="type-meta">Space saved</dt>
					<dd class="mt-0.5 text-sm font-semibold tabular-nums">
						{formatSize(agent.lifetimeSavedBytes)}
					</dd>
				</div>
			</dl>
		</section>

		<section
			class="grid gap-2 border-t px-4 py-4 sm:px-5"
			aria-label="GPU tests of {agent.hostname}"
		>
			<h3 class="text-sm font-medium">GPU tests</h3>
			{#if agent.devices.length === 0}
				<p class="type-meta">No GPU found. Check the device flags on the container.</p>
			{:else}
				<ul class="flex flex-wrap gap-1.5" aria-label="Tested capabilities">
					{#each CARD_CAPABILITIES as { capability, label } (capability)}
						{@const summary = summarizeCapability(agent, capability)}
						{@const outcome = TEST_OUTCOMES[summary.status]}
						<li>
							{#if summary.status === CapabilityStatus.FAILED}
								<DetailPopover class="w-72" align="start">
									{#snippet trigger(props)}
										<button
											{...props}
											type="button"
											class={cn(
												'flex items-center gap-1 rounded-md px-1.5 py-1 text-xs underline decoration-dotted underline-offset-4',
												TONE_SOFT[outcome.tone]
											)}
											aria-label="{label}: failed"
										>
											<X class="size-3.5" aria-hidden="true" />
											{label}
											{outcome.text}
										</button>
									{/snippet}
									<ul class="type-meta break-words">
										{#each summary.errors as error, i (i)}
											<li>{error}</li>
										{/each}
									</ul>
								</DetailPopover>
							{:else}
								<span
									class={cn(
										'flex items-center gap-1 rounded-md px-1.5 py-1 text-xs',
										TONE_SOFT[outcome.tone]
									)}
								>
									{#if summary.status === CapabilityStatus.PASSED}
										<Check class="size-3.5" aria-hidden="true" />
									{:else}
										<Minus class="size-3.5" aria-hidden="true" />
									{/if}
									{label}
									{outcome.text}
								</span>
							{/if}
						</li>
					{/each}
				</ul>
				{#each agent.devices.filter((device) => !device.healthy) as device (device.id)}
					<p class={cn('text-xs', TONE_TEXT[StatusTone.ACTION])}>
						{device.name} is unhealthy. It takes no jobs.
					</p>
				{/each}
				<details class="group/test">
					<summary
						class="inline-flex cursor-pointer list-none items-center gap-1 text-sm font-medium text-primary underline-offset-4 hover:underline"
					>
						Test details
						<ChevronDown class="size-3.5 group-open/test:rotate-180" aria-hidden="true" />
					</summary>
					<ul class="mt-2 grid gap-2 rounded-lg border p-3 text-sm">
						{#each agent.devices as device (device.id)}
							<li class="grid gap-1">
								<span class="font-medium">{device.name} · Driver {device.driver}</span>
								{#each CARD_CAPABILITIES as { capability, label } (capability)}
									<p class="type-meta break-words">{label} {deviceOutcome(device, capability)}</p>
								{/each}
							</li>
						{/each}
					</ul>
					<Button
						variant="outline"
						size="sm"
						class="mt-2"
						disabled={busy || !agent.online}
						onclick={() => manager.retest(agent)}
					>
						<RefreshCw />
						Run tests again
					</Button>
				</details>
			{/if}
		</section>

		<details class="group/settings border-t">
			<summary
				class="flex cursor-pointer list-none items-center justify-between gap-2 px-4 py-3 text-sm font-medium hover:bg-muted/50 sm:px-5"
			>
				Agent settings
				<ChevronDown
					class="size-4 text-muted-foreground group-open/settings:rotate-180"
					aria-hidden="true"
				/>
			</summary>
			<div class="grid gap-2 px-4 pb-4 sm:px-5">
				<p class="type-meta">
					Agent {agent.version} · FFmpeg {agent.ffmpegVersion || 'unknown'}
				</p>
				<div class="flex flex-wrap items-center gap-2">
					<Select.Root type="single" value={slotsValue} onValueChange={onSlots} disabled={busy}>
						<Select.Trigger size="sm" aria-label="Slots per GPU" class="w-32">
							{slotsLabel}
						</Select.Trigger>
						<Select.Content>
							<Select.Item value={DEFAULT_SLOTS} label="Default slots" />
							{#each slotRange() as slots (slots)}
								<Select.Item value={String(slots)} label={`${slots} per GPU`} />
							{/each}
						</Select.Content>
					</Select.Root>
					<Select.Root
						type="single"
						value={agent.mode}
						onValueChange={(mode) => void manager.setMode(agent, mode as TransferMode)}
						disabled={busy}
					>
						<Select.Trigger size="sm" aria-label="Transfer mode" class="w-36">
							{TRANSFER_MODE_LABELS[agent.mode as TransferMode] ?? agent.mode}
						</Select.Trigger>
						<Select.Content>
							{#each Object.values(TransferMode) as mode (mode)}
								<Select.Item value={mode} label={TRANSFER_MODE_LABELS[mode]} />
							{/each}
						</Select.Content>
					</Select.Root>
				</div>
			</div>
		</details>
	</article>
</li>
