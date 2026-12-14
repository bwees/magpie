<script lang="ts">
	import type { Component } from 'svelte';
	import { cn } from '$lib/utils';
	import { TONE_SOFT, type StatusTone } from './status';

	let { icon: Icon, tone }: { icon: Component<{ class?: string }>; tone: StatusTone } = $props();
</script>

<span
	class={cn(
		'mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full',
		TONE_SOFT[tone]
	)}
	aria-hidden="true"
>
	<Icon class="size-3.5" />
</span>
