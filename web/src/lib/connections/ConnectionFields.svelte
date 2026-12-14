<script lang="ts">
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import Eye from '@lucide/svelte/icons/eye';
	import EyeOff from '@lucide/svelte/icons/eye-off';
	import { SvelteSet } from 'svelte/reactivity';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import * as Tooltip from '$lib/components/ui/tooltip';
	import type { ConnectionForm } from './connections-state.svelte';
	import { SECRET_MASK, type FieldSpec } from './services';

	let { form, disabled = false }: { form: ConnectionForm; disabled?: boolean } = $props();

	const STORED_SECRET_PLACEHOLDER = 'Saved · paste a new one to replace it';

	const revealed = new SvelteSet<string>();
	const fields = $derived(form.spec.fields.filter((field) => !field.pathMapping));
	const mapping = $derived(form.spec.fields.filter((field) => field.pathMapping));
	const idFor = (field: FieldSpec) => `${form.spec.path}-${field.key}`;
	const stored = (field: FieldSpec) => field.secret && form.values[field.key] === SECRET_MASK;
	const revealLabel = (field: FieldSpec) =>
		`${revealed.has(field.key) ? 'Hide' : 'Show'} ${field.label}`;

	function toggleReveal(field: FieldSpec) {
		if (revealed.has(field.key)) revealed.delete(field.key);
		else revealed.add(field.key);
	}
</script>

{#snippet secretInput(field: FieldSpec)}
	<div class="relative">
		<Input
			id={idFor(field)}
			type={revealed.has(field.key) ? 'text' : 'password'}
			autocomplete="off"
			class="pr-10"
			placeholder={stored(field) ? STORED_SECRET_PLACEHOLDER : field.placeholder}
			value={stored(field) ? '' : form.values[field.key]}
			oninput={(event) => (form.values[field.key] = event.currentTarget.value)}
			{disabled}
		/>
		<Tooltip.Root>
			<Tooltip.Trigger>
				{#snippet child({ props })}
					<button
						{...props}
						type="button"
						class="absolute inset-y-0 right-0 flex w-10 items-center justify-center rounded-r-md text-muted-foreground hover:text-foreground"
						aria-label={revealLabel(field)}
						aria-pressed={revealed.has(field.key)}
						onclick={() => toggleReveal(field)}
					>
						{#if revealed.has(field.key)}<EyeOff class="size-4" />{:else}<Eye class="size-4" />{/if}
					</button>
				{/snippet}
			</Tooltip.Trigger>
			<Tooltip.Content>{revealLabel(field)}</Tooltip.Content>
		</Tooltip.Root>
	</div>
{/snippet}

<Tooltip.Provider>
	<div class="grid gap-4">
		<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
			{#each fields as field (field.key)}
				<div class="grid min-w-0 content-start gap-1.5">
					<Label for={idFor(field)}>{field.label}</Label>
					{#if field.secret}
						{@render secretInput(field)}
					{:else}
						<Input
							id={idFor(field)}
							type="text"
							autocomplete="off"
							placeholder={field.placeholder}
							bind:value={form.values[field.key]}
							{disabled}
						/>
					{/if}
					{#if field.help}
						<p class="type-meta">{field.help}</p>
					{/if}
				</div>
			{/each}
		</div>
		{#if mapping.length > 0}
			<fieldset class="grid gap-3 rounded-lg bg-muted/40 p-3">
				<legend class="contents">
					<span class="type-row">
						Path mapping <span class="font-normal text-muted-foreground">· optional</span>
					</span>
				</legend>
				<p class="type-meta">
					Fill these in only when qBittorrent and Magpie see the download folder at different paths,
					for example in two Docker containers.
				</p>
				<div class="grid items-end gap-2 sm:grid-cols-[1fr_auto_1fr]">
					{#each mapping as field, index (field.key)}
						{#if index > 0}
							<ArrowRight class="mb-2.5 hidden size-4 text-muted-foreground sm:block" />
						{/if}
						<div class="grid min-w-0 gap-1.5">
							<Label for={idFor(field)} class="type-meta">{field.label}</Label>
							<Input
								id={idFor(field)}
								class="bg-background font-mono"
								placeholder={field.placeholder}
								bind:value={form.values[field.key]}
								{disabled}
							/>
						</div>
					{/each}
				</div>
			</fieldset>
		{/if}
	</div>
</Tooltip.Provider>
