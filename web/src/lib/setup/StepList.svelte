<script lang="ts">
	import Check from '@lucide/svelte/icons/check';
	import SkipForward from '@lucide/svelte/icons/skip-forward';
	import X from '@lucide/svelte/icons/x';
	import { StatusTone, TONE_SOFT } from '$lib/components/status';
	import { cn } from '$lib/utils';
	import type { SetupWizard } from './setup-wizard.svelte';
	import { StepOutcome, WIZARD_STEPS } from './steps';

	let { wizard }: { wizard: SetupWizard } = $props();
</script>

<ol class="grid gap-0.5" aria-label="Setup steps">
	{#each WIZARD_STEPS as spec, index (spec.step)}
		{@const outcome = wizard.outcomes[spec.step]}
		{@const active = index === wizard.index}
		{@const failed = active && wizard.blocked}
		<li class="min-w-0">
			<button
				type="button"
				class={cn(
					'flex w-full items-center gap-3 rounded-lg px-2.5 py-2 text-left text-sm',
					active ? 'bg-muted font-medium text-foreground' : 'text-muted-foreground',
					wizard.canVisit(index) && !active && 'hover:bg-muted/60 hover:text-foreground'
				)}
				aria-current={active ? 'step' : undefined}
				disabled={!wizard.canVisit(index)}
				onclick={() => wizard.visit(index)}
			>
				<span
					class={cn(
						'flex size-6 shrink-0 items-center justify-center rounded-full text-xs font-medium tabular-nums ring-1 ring-foreground/15',
						outcome === StepOutcome.DONE && cn(TONE_SOFT[StatusTone.DONE], 'ring-0'),
						active && outcome !== StepOutcome.DONE && 'text-primary ring-2 ring-primary',
						failed && cn(TONE_SOFT[StatusTone.ACTION], 'ring-status-action')
					)}
				>
					{#if failed}
						<X class="size-3.5" />
					{:else if outcome === StepOutcome.DONE}
						<Check class="size-3.5" />
					{:else if outcome === StepOutcome.SKIPPED}
						<SkipForward class="size-3.5" />
					{:else}
						{index + 1}
					{/if}
				</span>
				<span class="min-w-0 flex-1 truncate">{spec.label}</span>
				{#if outcome === StepOutcome.SKIPPED}
					<span class="text-xs text-muted-foreground">Skipped</span>
				{:else if !spec.required && outcome === StepOutcome.PENDING}
					<span class="text-xs text-muted-foreground">Optional</span>
				{/if}
			</button>
		</li>
	{/each}
</ol>
