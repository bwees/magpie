<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import { Button } from '$lib/components/ui/button';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import type { RequestResponse } from '$lib/sdk';
	import type { ProfileOptions } from '$lib/settings/quality/profile-options.svelte';
	import type { RequestsPage } from './requests-page.svelte';

	/** The main part approves with the default profile. The chevron picks another profile. */
	let {
		request,
		page,
		profiles
	}: { request: RequestResponse; page: RequestsPage; profiles: ProfileOptions } = $props();

	const PICK_PROFILE = 'Approve with another quality profile';

	const busy = $derived(page.busy.has(request.id));
	const approving = $derived(page.isApproving(request));
</script>

<div class="flex min-w-0">
	<Button
		size="sm"
		class="flex-1 rounded-r-none md:flex-none"
		disabled={busy}
		onclick={() => page.approveWith(request)}
	>
		{approving ? 'Approving…' : 'Approve'}
	</Button>
	<DropdownMenu.Root onOpenChange={(open) => open && void page.loadDefaultProfile()}>
		<DropdownMenu.Trigger disabled={busy}>
			{#snippet child({ props })}
				<Button
					{...props}
					size="icon-sm"
					class="rounded-l-none border-l border-primary-foreground/25"
					title={PICK_PROFILE}
					aria-label={PICK_PROFILE}
				>
					<ChevronDown />
				</Button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-56">
			<DropdownMenu.Label>Approve with profile</DropdownMenu.Label>
			{#each profiles.profiles as profile (profile.id)}
				<DropdownMenu.Item onSelect={() => page.approveWith(request, profile.id)}>
					{profile.name}
					{#if profile.id === page.defaultProfileId}
						<span class="ml-auto text-xs text-muted-foreground">Default</span>
					{/if}
				</DropdownMenu.Item>
			{:else}
				<p class="type-meta px-2 py-1.5">{profiles.error ?? 'Loading profiles…'}</p>
			{/each}
		</DropdownMenu.Content>
	</DropdownMenu.Root>
</div>
