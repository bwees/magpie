<script lang="ts">
	import { fly } from 'svelte/transition';
	import { Button } from '$lib/components/ui/button';
	import { TONE_DOT, StatusTone } from '$lib/components/status';
	import { cn } from '$lib/utils';
	import type { SettingsFormManager } from './settings-form.svelte';

	const ENTER = { y: 16, duration: 150 };

	let { form }: { form: SettingsFormManager } = $props();

	const count = $derived(form.dirtyCount);
</script>

{#if count > 0}
	<div
		transition:fly={ENTER}
		class="sticky bottom-[calc(--spacing(20)+env(safe-area-inset-bottom))] z-30 mt-4 flex items-center gap-2 rounded-xl bg-popover/95 py-2.5 pr-2.5 pl-4 shadow-lg ring-1 ring-foreground/15 backdrop-blur md:bottom-6"
		role="region"
		aria-label="Unsaved changes"
	>
		<span class={cn('size-2 shrink-0 rounded-full', TONE_DOT[StatusTone.WAITING])}></span>
		<p class="min-w-0 flex-1 text-sm whitespace-nowrap">
			<span class="font-medium">Unsaved changes</span>
			<span class="hidden text-muted-foreground sm:inline">
				· {count}
				{count === 1 ? 'setting' : 'settings'}
			</span>
		</p>
		<Button variant="ghost" disabled={form.saving} onclick={() => form.discard()}>Discard</Button>
		<Button disabled={form.saving} onclick={() => form.save()}>
			{#if form.saving}Saving…{:else}Save<span class="hidden sm:inline">&nbsp;changes</span>{/if}
		</Button>
	</div>
{/if}
