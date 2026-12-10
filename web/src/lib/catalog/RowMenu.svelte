<script lang="ts">
	import type { Snippet } from 'svelte';
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import { Button } from '$lib/components/ui/button';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import * as Tooltip from '$lib/components/ui/tooltip';

	/** The "…" actions of a season or episode row. label names the row: "Actions for S04E02". */
	let { label, children }: { label: string; children: Snippet } = $props();
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props: menuProps })}
			<Tooltip.Root>
				<Tooltip.Trigger {...menuProps}>
					{#snippet child({ props })}
						<Button
							{...props}
							size="icon-sm"
							variant="ghost"
							class="text-muted-foreground"
							aria-label={label}
						>
							<Ellipsis />
						</Button>
					{/snippet}
				</Tooltip.Trigger>
				<Tooltip.Content>{label}</Tooltip.Content>
			</Tooltip.Root>
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content align="end" class="w-52">
		{@render children()}
	</DropdownMenu.Content>
</DropdownMenu.Root>
