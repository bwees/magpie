<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { TitleResponse } from '$lib/sdk';
	import { ImageWidth, sizedImage, titlePath } from './images';
	import PosterImage from './PosterImage.svelte';

	/** One title in a Library list: a small poster, the name, one muted line, and what the list adds. */
	let { title, meta, children }: { title: TitleResponse; meta: string; children?: Snippet } =
		$props();
</script>

<!-- A library can hold thousands of titles. The browser skips the rows outside the screen. -->
<li
	class="relative flex h-14 min-w-0 items-center gap-3 rounded-lg px-2 [content-visibility:auto] transition-colors hover:bg-muted/50"
>
	<PosterImage
		src={sizedImage(title.images.poster, ImageWidth.THUMB)}
		alt=""
		class="w-7 shrink-0 rounded-sm"
	/>
	<div class="min-w-0 flex-1">
		<a
			href={titlePath(title.id)}
			title={title.name}
			class="type-row block truncate outline-none after:absolute after:inset-0 after:rounded-lg focus-visible:after:ring-2 focus-visible:after:ring-inset focus-visible:after:ring-ring/50"
		>
			{title.name}
		</a>
		<p class="type-meta truncate tabular-nums">{meta}</p>
	</div>
	{@render children?.()}
</li>
