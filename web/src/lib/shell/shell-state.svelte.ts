import { createContext } from 'svelte';
import { IsMobile } from '$lib/hooks/is-mobile.svelte';
import { SIDEBAR_COOKIE_NAME } from '$lib/components/ui/sidebar/constants';
import { LibraryPage } from '$lib/catalog/library-page.svelte';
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
	parentOf,
	type BackLink,
	type NavItem
} from '$lib/navigation/nav';
import { Trail } from '$lib/navigation/trail.svelte';
import type { LiveEvents } from '$lib/activity/activity-source';
import { AttentionList } from '$lib/activity/attention-list.svelte';
import { LivePipeline } from '$lib/activity/live-pipeline.svelte';

export enum ToastPosition {
	DESKTOP = 'bottom-right',
	PHONE = 'top-center'
}

const SIDEBAR_EXPANDED = 'true';
const WIDE_WINDOW = '(min-width: 1280px)';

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

/** The user's last choice. Without one, the sidebar shows its labels when the window has room. */
function readSidebarExpanded(): boolean {
	const saved = document.cookie
		.split('; ')
		.find((cookie) => cookie.startsWith(`${SIDEBAR_COOKIE_NAME}=`));
	return saved
		? saved === `${SIDEBAR_COOKIE_NAME}=${SIDEBAR_EXPANDED}`
		: window.matchMedia(WIDE_WINDOW).matches;
}

export class ShellState {
	readonly #isMobile = new IsMobile();

	sidebarOpen = $state(readSidebarExpanded());
	readonly pendingRequests = new PendingRequests();
	/** "Needs you" and the Home badge; admins only. */
	readonly attention = new AttentionList();
	/** "In progress" and the Activity badge; admins only. */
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

	/** Kept while the app is open, so Back from a title shows the library at once at the same place. */
	readonly library = new LibraryPage();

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

	readonly trail = new Trail();
	#role = NavRole.REQUESTER;

	/** The Back link of a page below a nav page or outside the nav. A direct visit goes to the parent. */
	backFrom(pathname: string): BackLink | undefined {
		const parent = parentOf(pathname);
		if (!parent) return undefined;
		return backTarget(this.trail.previous, mayOpen(parent, this.#role) ? parent : Route.HOME);
	}

	applyRole(role: NavRole): void {
		this.#role = role;
	}

	/** The search placeholder names what the user can do with a result. */
	searchPlaceholder(role: NavRole): string {
		return SEARCH_PLACEHOLDERS[role];
	}
}

export const [getShell, setShell] = createContext<ShellState>();
