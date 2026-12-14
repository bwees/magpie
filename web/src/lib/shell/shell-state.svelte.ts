import { createContext } from 'svelte';
import { IsMobile } from '$lib/hooks/is-mobile.svelte';
import { SIDEBAR_COOKIE_NAME } from '$lib/components/ui/sidebar/constants';
import { TitleSearch } from '$lib/catalog/title-search.svelte';
import { PendingRequests } from '$lib/requests/pending-requests.svelte';
import { SearchRequests } from '$lib/requests/search-requests.svelte';
import {
	BadgeSource,
	NavAction,
	NavRole,
	Route,
	backTarget,
	mayOpen,
	navItemFor,
	type BackLink,
	type NavItem
} from '$lib/navigation/nav';
import type { LiveEvents } from '$lib/activity/activity-source';
import { AttentionList } from '$lib/activity/attention-list.svelte';
import { LivePipeline } from '$lib/activity/live-pipeline.svelte';

export enum ToastPosition {
	DESKTOP = 'bottom-right',
	PHONE = 'top-center'
}

const SIDEBAR_EXPANDED = 'true';

const BADGE_LABELS: Record<BadgeSource, (count: number) => string> = {
	[BadgeSource.ATTENTION]: (count) =>
		`${count} ${count === 1 ? 'problem needs' : 'problems need'} you`,
	[BadgeSource.PENDING_REQUESTS]: (count) =>
		`${count} pending ${count === 1 ? 'request' : 'requests'}`,
	[BadgeSource.LIVE_JOBS]: () => 'Work is running'
};

const SEARCH_PLACEHOLDERS: Record<NavRole, string> = {
	[NavRole.ADMIN]: 'Search or add titles',
	[NavRole.FILE_MANAGER]: 'Search or request titles',
	[NavRole.REQUESTER]: 'Search or request titles'
};

function readSidebarExpanded(): boolean {
	return document.cookie
		.split('; ')
		.some((cookie) => cookie === `${SIDEBAR_COOKIE_NAME}=${SIDEBAR_EXPANDED}`);
}

export class ShellState {
	readonly #isMobile = new IsMobile();

	sidebarOpen = $state(readSidebarExpanded());
	readonly pendingRequests = new PendingRequests();
	/** "Needs you" and the Home badge; admins only. */
	readonly attention = new AttentionList();
	/** "Live now" and the Activity badge; admins only. */
	readonly livePipeline = new LivePipeline();
	badges: Record<BadgeSource, number> = $derived({
		[BadgeSource.ATTENTION]: this.attention.count,
		[BadgeSource.PENDING_REQUESTS]: this.pendingRequests.count,
		[BadgeSource.LIVE_JOBS]: this.livePipeline.count
	});

	/** Loads the badges and follows them until the returned function is called. */
	watchBadges(live: LiveEvents, admin: boolean): () => void {
		void this.pendingRequests.load();
		const stops = [this.pendingRequests.watch(live)];
		if (admin) {
			void this.attention.load();
			void this.livePipeline.load();
			stops.push(this.attention.watch(live), this.livePipeline.watch(live));
		}
		return () => stops.forEach((stop) => stop());
	}

	get isMobile(): boolean {
		return this.#isMobile.current;
	}

	get toastPosition(): ToastPosition {
		return this.isMobile ? ToastPosition.PHONE : ToastPosition.DESKTOP;
	}

	/** The top-bar search, shared so the requester's Search tab can open it. */
	readonly search = new TitleSearch();
	/** Add and Request on the search's TMDB cards. */
	readonly searchRequests = new SearchRequests();

	run(action: NavAction): void {
		switch (action) {
			case NavAction.SEARCH:
				this.search.show();
				break;
		}
	}

	badgeFor(item: NavItem): number {
		return item.badge ? this.badges[item.badge] : 0;
	}

	badgeLabel(item: NavItem): string {
		return item.badge ? BADGE_LABELS[item.badge](this.badgeFor(item)) : '';
	}

	/** The previous in-app page, with its query. Undefined on a direct visit. */
	previousPage = $state<string | undefined>();
	/** Where Back goes on a direct visit. A title page sets Movies or TV from its kind. */
	backFallback = $state(Route.HOME);

	#role = NavRole.REQUESTER;

	/** A requester cannot open Movies or TV, so Back goes Home for them on a direct visit. */
	get back(): BackLink {
		const fallback = mayOpen(this.backFallback, this.#role) ? this.backFallback : Route.HOME;
		return backTarget(this.previousPage, fallback);
	}

	/** Records each in-app page change. from is undefined on the first page of a visit. */
	navigated(from: URL | undefined, to: URL | undefined): void {
		if (from && to && from.pathname !== to.pathname) {
			this.previousPage = from.pathname + from.search;
		}
	}

	/** Requesters get the icon rail only. */
	applyRole(role: NavRole): void {
		this.#role = role;
		if (role === NavRole.REQUESTER) this.sidebarOpen = false;
	}

	/** The search placeholder names what the user can do with a result. */
	searchPlaceholder(role: NavRole): string {
		return SEARCH_PLACEHOLDERS[role];
	}

	pageFor(pathname: string): NavItem | undefined {
		return navItemFor(pathname);
	}
}

export const [getShell, setShell] = createContext<ShellState>();
