<script lang="ts">
	import { onMount, type Component } from 'svelte';
	import { goto } from '$app/navigation';
	import Bell from '@lucide/svelte/icons/bell';
	import BellOff from '@lucide/svelte/icons/bell-off';
	import CircleCheck from '@lucide/svelte/icons/circle-check';
	import Cpu from '@lucide/svelte/icons/cpu';
	import Download from '@lucide/svelte/icons/download';
	import FileVideo from '@lucide/svelte/icons/file-video-camera';
	import FileWarning from '@lucide/svelte/icons/file-warning';
	import Inbox from '@lucide/svelte/icons/inbox';
	import MessageSquareWarning from '@lucide/svelte/icons/message-square-warning';
	import ServerOff from '@lucide/svelte/icons/server-off';
	import { toast } from 'svelte-sonner';
	import LoadError from '$lib/components/LoadError.svelte';
	import { StatusTone, TONE_SOFT, TONE_TEXT } from '$lib/components/status';
	import { Button } from '$lib/components/ui/button';
	import * as Popover from '$lib/components/ui/popover';
	import { Separator } from '$lib/components/ui/separator';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { formatClockTime, formatRelative } from '$lib/format';
	import { getLive } from '$lib/live/live-client.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { NOTIFICATION_SETTINGS_PATH } from '$lib/navigation/nav';
	import type { NotificationResponse } from '$lib/sdk';
	import { cn } from '$lib/utils';
	import { NotificationKind, linkLabel } from './bell-rows';
	import { NotificationInbox } from './notification-inbox.svelte';
	import { SDK_NOTIFICATIONS } from './notification-source';

	const SKELETON_ROWS = ['first', 'second', 'third'];
	/** More than this many unread shows "9+" in the count. */
	const MAX_COUNT = 9;

	const KIND_ICONS: Partial<Record<string, Component<{ class?: string }>>> = {
		[NotificationKind.REQUEST_PENDING]: Inbox,
		[NotificationKind.REQUEST_APPROVED]: Inbox,
		[NotificationKind.REQUEST_DECLINED]: Inbox,
		[NotificationKind.REQUEST_AVAILABLE]: CircleCheck,
		[NotificationKind.ISSUE_REPORTED]: MessageSquareWarning,
		[NotificationKind.ISSUE_REPLY]: MessageSquareWarning,
		[NotificationKind.ISSUE_RESOLVED]: MessageSquareWarning,
		[NotificationKind.IMPORT_FAILED]: FileWarning,
		[NotificationKind.TRANSCODE_FAILED]: Cpu,
		[NotificationKind.SERVICE_UNREACHABLE]: ServerOff,
		[NotificationKind.AGENT_OFFLINE]: ServerOff,
		[NotificationKind.GRABBED]: Download,
		[NotificationKind.IMPORTED]: FileVideo,
		[NotificationKind.TRANSCODED]: Cpu
	};

	/** Problems are red until they clear. The rest are grey. */
	const PROBLEM_KINDS: string[] = [
		NotificationKind.IMPORT_FAILED,
		NotificationKind.TRANSCODE_FAILED,
		NotificationKind.SERVICE_UNREACHABLE,
		NotificationKind.AGENT_OFFLINE,
		NotificationKind.ISSUE_REPORTED
	];

	const inbox = new NotificationInbox(SDK_NOTIFICATIONS);
	const live = getLive();
	let open = $state(false);
	const countText = $derived(
		inbox.unreadCount > MAX_COUNT ? `${MAX_COUNT}+` : String(inbox.unreadCount)
	);

	onMount(() => {
		void inbox.load();
		return inbox.connect(live, (created) => toast(created.title));
	});

	function follow(item: NotificationResponse): void {
		open = false;
		void inbox.markRead(item);
		if (item.link) void goto(item.link);
	}

	function tone(item: NotificationResponse): StatusTone {
		if (item.resolvedAt) return StatusTone.DONE;
		return PROBLEM_KINDS.includes(item.kind) ? StatusTone.ACTION : StatusTone.INFO;
	}
</script>

<Popover.Root bind:open>
	<Popover.Trigger>
		{#snippet child({ props })}
			<Button
				{...props}
				variant="ghost"
				size="icon"
				class="relative rounded-full"
				aria-label={inbox.hasUnread
					? `Notifications, ${inbox.unreadCount} unread`
					: 'Notifications'}
				title="Notifications"
			>
				<Bell class="size-4" />
				{#if inbox.hasUnread}
					<span
						class="absolute top-0.5 right-0.5 min-w-4 rounded-full bg-primary px-1 text-center text-[10px] leading-4 font-semibold text-primary-foreground tabular-nums"
						aria-hidden="true"
					>
						{countText}
					</span>
				{/if}
			</Button>
		{/snippet}
	</Popover.Trigger>
	<Popover.Content align="end" class="w-[calc(100vw-2rem)] max-w-sm gap-0 p-0">
		<div class="flex items-center justify-between gap-2 px-4 py-3">
			<h2 class="text-sm font-medium">
				Notifications
				{#if inbox.hasUnread}
					<span class="type-meta ml-1 font-normal">{inbox.unreadCount} unread</span>
				{/if}
			</h2>
			<Button
				variant="ghost"
				size="sm"
				class="h-7 text-xs"
				disabled={!inbox.hasUnread}
				onclick={() => inbox.markAllRead()}
			>
				Mark all read
			</Button>
		</div>
		<Separator />
		<div class="max-h-[min(28rem,60vh)] overflow-y-auto">
			{#if inbox.status === LoadStatus.LOADING}
				<div class="grid gap-3 p-4" role="status" aria-label="Loading notifications">
					{#each SKELETON_ROWS as key (key)}
						<Skeleton class="h-10 w-full" />
					{/each}
				</div>
			{:else if inbox.status === LoadStatus.ERROR}
				<LoadError
					what="notifications"
					detail={inbox.error}
					onRetry={() => inbox.load()}
					class="p-4"
				/>
			{:else if inbox.empty}
				<div class="flex flex-col items-center gap-2 p-6 text-center">
					<BellOff class="size-5 text-muted-foreground" />
					<p class="type-meta">No notifications</p>
				</div>
			{:else}
				<ul>
					{#each inbox.items as item (item.id)}
						{@const unread = inbox.isUnread(item)}
						{@const Icon = KIND_ICONS[item.kind] ?? Bell}
						{@const goes = linkLabel(item.link)}
						<li>
							<button
								type="button"
								class={cn(
									'flex w-full gap-3 px-4 py-3 text-left hover:bg-muted focus-visible:bg-muted focus-visible:outline-none',
									item.resolvedAt && 'opacity-60'
								)}
								onclick={() => follow(item)}
							>
								<span
									class={cn(
										'mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full',
										TONE_SOFT[tone(item)]
									)}
									aria-hidden="true"
								>
									<Icon class="size-3.5" />
								</span>
								<span class="grid min-w-0 flex-1 gap-0.5">
									<span class={cn('text-sm break-words', unread && 'font-medium')}>
										{item.title}
										{#if unread}<span class="sr-only">(unread)</span>{/if}
									</span>
									{#if item.body}
										<span class="type-meta line-clamp-2 break-words">{item.body}</span>
									{/if}
									<span class="type-meta flex flex-wrap items-center gap-x-2 gap-y-1">
										<time datetime={item.createdAt}>{formatRelative(item.createdAt)}</time>
										{#if item.resolvedAt}
											<span
												class={cn('rounded-full px-1.5 text-xs', TONE_SOFT[StatusTone.DONE])}
												data-slot="resolved-chip"
											>
												Resolved {formatClockTime(item.resolvedAt)}
											</span>
										{:else if goes}
											<span class={TONE_TEXT[StatusTone.PROCESSING]}>{goes}</span>
										{/if}
									</span>
								</span>
								{#if unread}
									<span class="mt-2 size-2 shrink-0 rounded-full bg-primary" aria-hidden="true"
									></span>
								{/if}
							</button>
						</li>
					{/each}
				</ul>
				{#if inbox.hasMore}
					<Button
						variant="ghost"
						size="sm"
						class="w-full rounded-none"
						disabled={inbox.loadingMore}
						onclick={() => inbox.loadMore()}
					>
						{inbox.loadingMore ? 'Loading…' : 'Show older'}
					</Button>
				{/if}
			{/if}
		</div>
		<Separator />
		<a
			href={NOTIFICATION_SETTINGS_PATH}
			class="block px-4 py-2.5 text-center text-xs text-muted-foreground hover:text-foreground"
			onclick={() => (open = false)}
		>
			Notification settings
		</a>
	</Popover.Content>
</Popover.Root>
