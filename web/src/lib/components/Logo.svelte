<script lang="ts">
	import logo from '$lib/assets/logo.svg?no-inline';

	let { class: className }: { class?: string } = $props();
</script>

<svg viewBox="0 0 512 512" class={className} aria-hidden="true">
	<use href="{logo}#mark" />
</svg>
