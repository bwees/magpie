<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		label,
		help,
		id,
		inline = false,
		children,
		below
	}: {
		label: string;
		help?: string | Snippet;
		/** The control's id, so the label focuses it. */
		id?: string;
		/** Keep the control next to the label on a phone too, for a switch. */
		inline?: boolean;
		children?: Snippet;
		/** Full-width content under the label row, such as a list of chips or an error. */
		below?: Snippet;
	} = $props();
</script>

<div class="grid scroll-mt-20 gap-3 px-4 py-4 sm:px-5" data-setting>
	<div
		class={[
			'flex gap-x-6 gap-y-2.5',
			inline
				? 'items-center justify-between'
				: 'flex-col sm:flex-row sm:items-center sm:justify-between'
		]}
	>
		<div class="grid min-w-0 gap-0.5">
			<label for={id} class="type-row">{label}</label>
			{#if typeof help === 'string'}
				<p class="type-meta">{help}</p>
			{:else if help}
				<p class="type-meta">{@render help()}</p>
			{/if}
		</div>
		{#if children}
			<div class="shrink-0">{@render children()}</div>
		{/if}
	</div>
	{@render below?.()}
</div>
