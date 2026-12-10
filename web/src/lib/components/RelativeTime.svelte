<script lang="ts">
	import { formatFullDate, formatRelative } from '$lib/format';
	import { cn } from '$lib/utils';

	/** "3 min ago", with the full date on hover. now comes from a clock store when the page has one. */
	let { at, now, class: className }: { at: string; now?: number; class?: string } = $props();
</script>

<time datetime={at} title={formatFullDate(at)} class={cn('whitespace-nowrap', className)}>
	{formatRelative(at, now)}
</time>
