<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import { titlePath } from '$lib/catalog/images';
	import { StatusTone, TONE_SOFT, TONE_TEXT } from '$lib/components/status';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { formatClockTime, formatFullDate } from '$lib/format';
	import { cn } from '$lib/utils';
	import { CATEGORY_ICONS, categoryTone } from './event-icons';
	import { episodeScope, foldSteps, handledLabel, type Run } from './run-log';

	/** One run in the log: what Magpie did for one title, agent or service in one sitting. */
	let {
		run,
		open,
		onToggle,
		clock = false
	}: {
		run: Run;
		open: boolean;
		onToggle: () => void;
		/** Under a past day header the row shows the clock time, not "3 h ago". */
		clock?: boolean;
	} = $props();

	const FACT_SEPARATOR = ' · ';
	const TIME_CLASS = 'type-meta ml-auto shrink-0 pl-1 tabular-nums';

	const Icon = $derived(CATEGORY_ICONS[run.category]);
	const scope = $derived(episodeScope(run.episodes));
	const steps = $derived(open ? foldSteps(run.entries) : []);
	const stepsId = $derived(`steps-${run.key}`);
</script>

<li class="flex gap-3 px-4 py-3" data-slot="run-row">
	<span
		class={cn(
			'mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full',
			TONE_SOFT[categoryTone(run.category)]
		)}
		aria-hidden="true"
	>
		<Icon class="size-3.5" />
	</span>
	<div class="min-w-0 flex-1">
		<div class="flex min-w-0 items-baseline gap-2">
			{#if run.titleId && run.subject}
				<a href={titlePath(run.titleId)} class="type-row truncate hover:underline">{run.subject}</a>
			{:else}
				<span class="type-row truncate">{run.subject || run.headline}</span>
			{/if}
			{#if scope}
				<span class="type-meta shrink-0">{scope}</span>
			{/if}
			{#if clock}
				<time class={TIME_CLASS} datetime={run.newest} title={formatFullDate(run.newest)}>
					{formatClockTime(run.newest)}
				</time>
			{:else}
				<RelativeTime at={run.newest} class={TIME_CLASS} />
			{/if}
		</div>
		<p class="type-meta mt-0.5">
			<span
				class={cn(categoryTone(run.category) === StatusTone.DONE && TONE_TEXT[StatusTone.DONE])}
			>
				{run.subject ? run.headline : ''}
			</span>
			{#if run.facts.length > 0}
				<span>{FACT_SEPARATOR}{run.facts.join(FACT_SEPARATOR)}</span>
			{/if}
		</p>
		{#if run.handled.length > 0 || run.needsYou || run.entries.length > 1}
			<div class="mt-1.5 flex flex-wrap items-center gap-1.5">
				{#each run.handled as handled (handled.kind)}
					<span class={cn('rounded-full px-2 text-xs leading-5', TONE_SOFT[StatusTone.WAITING])}>
						{handledLabel(handled)}
					</span>
				{/each}
				{#if run.needsYou}
					<span class={cn('rounded-full px-2 text-xs leading-5', TONE_SOFT[StatusTone.WAITING])}>
						In Needs you
					</span>
				{/if}
				{#if run.entries.length > 1}
					<button
						type="button"
						class="type-meta inline-flex items-center gap-0.5 rounded hover:text-foreground"
						aria-expanded={open}
						aria-controls={stepsId}
						onclick={onToggle}
					>
						{run.entries.length} steps
						<ChevronRight
							class={cn('size-3.5 transition-transform', open && 'rotate-90')}
							aria-hidden="true"
						/>
					</button>
				{/if}
			</div>
		{/if}
		{#if open}
			<ol id={stepsId} class="mt-2 flex flex-col gap-1 border-l pl-3">
				{#each steps as step (step.key)}
					<li class="type-meta flex items-baseline gap-2">
						<span class="min-w-0 flex-1 break-words">
							{step.text}{step.count > 1 ? ` ×${step.count}` : ''}
							{#if step.detail}
								<span class="block truncate font-mono text-xs" title={step.detail}
									>{step.detail}</span
								>
							{/if}
						</span>
						<time class="shrink-0 tabular-nums" datetime={step.at}>{formatClockTime(step.at)}</time>
					</li>
				{/each}
			</ol>
		{/if}
	</div>
</li>
