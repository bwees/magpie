<script lang="ts">
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import { ImageWidth, sizedImage, titlePath } from '$lib/catalog/images';
	import PosterImage from '$lib/catalog/PosterImage.svelte';
	import type { TitleDirectory } from '$lib/catalog/title-directory.svelte';
	import { TONE_TEXT } from '$lib/components/status';
	import ThinProgress from '$lib/components/ThinProgress.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import { cn } from '$lib/utils';
	import type { ActivityBoard } from './activity-board.svelte';
	import type { TitleWork, WorkLine } from './work-list';

	/** What downloads, runs on a GPU or imports now: one entry per title, one line per piece of work. */
	let {
		work,
		board,
		directory
	}: { work: TitleWork[]; board: ActivityBoard; directory: TitleDirectory } = $props();

	const UNKNOWN_TITLE = 'Unknown title';

	$effect(() => {
		void directory.ensure(work.map((title) => title.titleId));
	});

	function busy({ download, job }: WorkLine): boolean {
		if (download) return board.downloads.removing.has(download.id);
		return job !== undefined && board.jobs.busy.has(job.id);
	}
</script>

{#snippet menu({ facts, download, job }: WorkLine, label: string, disabled: boolean)}
	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<Button
					{...props}
					size="icon-sm"
					variant="ghost"
					class="-mr-1.5 text-muted-foreground"
					aria-label={label}
					title={label}
					{disabled}
				>
					<Ellipsis />
				</Button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-72">
			<DropdownMenu.Label class="type-meta font-normal">
				{#each facts as fact (fact)}
					<span class="block break-words">{fact}</span>
				{/each}
			</DropdownMenu.Label>
			<DropdownMenu.Separator />
			{#if download}
				<DropdownMenu.Item
					variant="destructive"
					onclick={() => board.downloads.askRemove(download)}
				>
					Remove download…
				</DropdownMenu.Item>
			{:else if job}
				<DropdownMenu.Item variant="destructive" onclick={() => board.jobs.cancel(job)}>
					Cancel job
				</DropdownMenu.Item>
			{/if}
		</DropdownMenu.Content>
	</DropdownMenu.Root>
{/snippet}

<ul class="@container divide-y rounded-xl border bg-card">
	{#each work as title (title.titleId)}
		{@const known = directory.get(title.titleId)}
		{@const name = title.name || known?.name || UNKNOWN_TITLE}
		<li class="flex gap-3 px-4 py-2" data-slot="title-work">
			<PosterImage
				src={sizedImage(known?.images.poster, ImageWidth.THUMB)}
				alt=""
				class="mt-0.5 w-8 shrink-0 self-start"
			/>
			<div class="min-w-0 flex-1">
				<a href={titlePath(title.titleId)} class="type-row block truncate hover:underline">
					{name}
				</a>
				<ul class="flex flex-col">
					{#each title.lines as line (line.key)}
						{@const subject = [name, line.scope].filter(Boolean).join(' ')}
						{@const waiting = line.percent === undefined}
						<li
							class="grid min-h-8 grid-cols-[minmax(0,1fr)_auto_2rem] items-center gap-x-3 @2xl:grid-cols-[14rem_minmax(0,1fr)_3rem_11rem_2rem]"
							data-slot="work-line"
						>
							<span
								class={cn('flex min-w-0 gap-2 text-sm', waiting && 'col-span-2 @2xl:col-span-4')}
							>
								{#if line.scope}
									<span class="shrink-0 tabular-nums">{line.scope}</span>
								{/if}
								<span class={cn('shrink-0', TONE_TEXT[line.tone])}>{line.step}</span>
								{#if waiting}
									<span class="type-meta truncate self-center">{line.detail}</span>
								{/if}
							</span>
							{#if !waiting}
								<ThinProgress
									percent={line.percent}
									tone={line.tone}
									label="{line.step} progress for {subject}"
									class="order-last col-span-3 mb-1.5 @2xl:order-none @2xl:col-span-1 @2xl:mb-0"
								/>
								<span class="type-meta text-right tabular-nums">{line.percent}%</span>
								<span
									class="type-meta order-last col-span-3 truncate pb-1 tabular-nums empty:hidden @2xl:order-none @2xl:col-span-1 @2xl:pb-0 @2xl:empty:block"
									>{line.detail}</span
								>
							{/if}
							<span class="flex h-8 items-center justify-end">
								{#if line.download || line.job}
									{@render menu(line, `More for ${subject}`, busy(line))}
								{/if}
							</span>
							{#if line.facts.length > 0}
								{@const [name, ...rest] = line.facts}
								<p class="order-last col-span-full flex pb-1.5 text-xs text-muted-foreground">
									<span class="truncate">{name}</span>
									<span class="shrink-0 whitespace-pre"
										>{rest.map((fact) => ` · ${fact}`).join('')}</span
									>
								</p>
							{/if}
						</li>
					{/each}
				</ul>
			</div>
		</li>
	{/each}
</ul>
