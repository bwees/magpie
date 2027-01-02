import type { Component } from 'svelte';
import House from '@lucide/svelte/icons/house';
import Inbox from '@lucide/svelte/icons/inbox';
import Library from '@lucide/svelte/icons/library';
import HardDrive from '@lucide/svelte/icons/hard-drive';
import Activity from '@lucide/svelte/icons/activity';
import Settings from '@lucide/svelte/icons/settings';
import Search from '@lucide/svelte/icons/search';
import { StatusTone } from '$lib/components/status';
import {
	SETTINGS_BASE,
	SETTINGS_SECTIONS,
	SettingsSection,
	settingsPath
} from '$lib/settings/sections';

export enum Route {
	HOME = '/',
	REQUESTS = '/requests',
	LIBRARY = '/library',
	STORAGE = '/storage',
	ACTIVITY = '/activity',
	SETTINGS = '/settings',
	ABOUT = '/about'
}

export enum BadgeSource {
	ATTENTION = 'ATTENTION',
	PENDING_REQUESTS = 'PENDING_REQUESTS',
	LIVE_JOBS = 'LIVE_JOBS'
}

export interface NavItem {
	label: string;
	route: Route;
	icon: Component;
	badge?: BadgeSource;
}

export interface NavGroup {
	label: string;
	items: NavItem[];
}

export const NAV_ITEMS = {
	HOME: { label: 'Home', route: Route.HOME, icon: House, badge: BadgeSource.ATTENTION },
	REQUESTS: {
		label: 'Requests',
		route: Route.REQUESTS,
		icon: Inbox,
		badge: BadgeSource.PENDING_REQUESTS
	},
	LIBRARY: { label: 'Library', route: Route.LIBRARY, icon: Library },
	STORAGE: { label: 'Storage', route: Route.STORAGE, icon: HardDrive },
	ACTIVITY: {
		label: 'Activity',
		route: Route.ACTIVITY,
		icon: Activity,
		badge: BadgeSource.LIVE_JOBS
	},
	SETTINGS: { label: 'Settings', route: Route.SETTINGS, icon: Settings }
} as const satisfies Record<string, NavItem>;

export const SIDEBAR_GROUPS: NavGroup[] = [
	{
		label: 'Media',
		items: [NAV_ITEMS.HOME, NAV_ITEMS.LIBRARY, NAV_ITEMS.REQUESTS, NAV_ITEMS.ACTIVITY]
	},
	{ label: 'System', items: [NAV_ITEMS.STORAGE, NAV_ITEMS.SETTINGS] }
];

export const BOTTOM_TABS: NavItem[] = [
	NAV_ITEMS.HOME,
	NAV_ITEMS.LIBRARY,
	NAV_ITEMS.REQUESTS,
	NAV_ITEMS.ACTIVITY
];

/** A bottom tab that opens something in place instead of navigating. */
export enum NavAction {
	SEARCH = 'SEARCH'
}

export interface ActionTab {
	label: string;
	icon: Component;
	action: NavAction;
}

export type BottomTab = NavItem | ActionTab;

export function isActionTab(tab: BottomTab): tab is ActionTab {
	return 'action' in tab;
}

export const SEARCH_TAB: ActionTab = { label: 'Search', icon: Search, action: NavAction.SEARCH };

/** Requesters see Home, Requests and title pages only. */
export const REQUESTER_SIDEBAR_GROUPS: NavGroup[] = [
	{ label: 'Browse', items: [NAV_ITEMS.HOME, NAV_ITEMS.REQUESTS] }
];

export const REQUESTER_BOTTOM_TABS: BottomTab[] = [NAV_ITEMS.HOME, SEARCH_TAB, NAV_ITEMS.REQUESTS];

/** File managers also get Activity, which shows them only their titles' downloads. */
export const FILE_MANAGER_SIDEBAR_GROUPS: NavGroup[] = [
	...REQUESTER_SIDEBAR_GROUPS,
	{ label: 'System', items: [NAV_ITEMS.ACTIVITY] }
];

export const FILE_MANAGER_BOTTOM_TABS: BottomTab[] = [...REQUESTER_BOTTOM_TABS, NAV_ITEMS.ACTIVITY];

/** Which navigation a signed-in user gets. */
export enum NavRole {
	ADMIN = 'ADMIN',
	FILE_MANAGER = 'FILE_MANAGER',
	REQUESTER = 'REQUESTER'
}

const SIDEBAR_GROUPS_BY_ROLE: Record<NavRole, NavGroup[]> = {
	[NavRole.ADMIN]: SIDEBAR_GROUPS,
	[NavRole.FILE_MANAGER]: FILE_MANAGER_SIDEBAR_GROUPS,
	[NavRole.REQUESTER]: REQUESTER_SIDEBAR_GROUPS
};

const BOTTOM_TABS_BY_ROLE: Record<NavRole, BottomTab[]> = {
	[NavRole.ADMIN]: BOTTOM_TABS,
	[NavRole.FILE_MANAGER]: FILE_MANAGER_BOTTOM_TABS,
	[NavRole.REQUESTER]: REQUESTER_BOTTOM_TABS
};

export const ACCOUNT_PATH = settingsPath(SettingsSection.ACCOUNT);
export const NOTIFICATION_SETTINGS_PATH = settingsPath(SettingsSection.NOTIFICATIONS);

/** The settings pages every user has, and the list that opens them. */
const PERSONAL_PATHS: string[] = [
	SETTINGS_BASE,
	...SETTINGS_SECTIONS.filter((spec) => spec.everyone).map((spec) => settingsPath(spec.section))
];

const ADMIN_ONLY_ITEMS: NavItem[] = [
	NAV_ITEMS.LIBRARY,
	NAV_ITEMS.STORAGE,
	NAV_ITEMS.ACTIVITY,
	NAV_ITEMS.SETTINGS
];

export function sidebarGroupsFor(role: NavRole): NavGroup[] {
	return SIDEBAR_GROUPS_BY_ROLE[role];
}

export function bottomTabsFor(role: NavRole): BottomTab[] {
	return BOTTOM_TABS_BY_ROLE[role];
}

/** Whether only admins may open pathname. */
export function isAdminOnly(pathname: string): boolean {
	if (PERSONAL_PATHS.includes(pathname)) {
		return false;
	}
	return ADMIN_ONLY_ITEMS.some((item) => ownsPath(item, pathname));
}

/** File managers open the Activity page itself, but not its admin sub-pages such as agents. */
export function mayOpen(pathname: string, role: NavRole): boolean {
	switch (role) {
		case NavRole.ADMIN:
			return true;
		case NavRole.FILE_MANAGER:
			return pathname === Route.ACTIVITY || !isAdminOnly(pathname);
		case NavRole.REQUESTER:
			return !isAdminOnly(pathname);
	}
}

const ALL_ITEMS: NavItem[] = Object.values(NAV_ITEMS);

/** A nav item owns its route and everything nested under it, except Home which owns only "/". */
export function ownsPath(item: NavItem, pathname: string): boolean {
	if (item.route === Route.HOME) {
		return pathname === Route.HOME;
	}
	return pathname === item.route || pathname.startsWith(`${item.route}/`);
}

/** The nav item a path belongs to, or undefined for pages outside the nav such as title pages. */
export function navItemFor(pathname: string): NavItem | undefined {
	return ALL_ITEMS.find((item) => ownsPath(item, pathname));
}

/**
 * Where Back goes from pathname on a direct visit. Undefined for a nav page, and for Settings, which has
 * its own section list.
 */
export function parentOf(pathname: string): Route | undefined {
	const item = navItemFor(pathname);
	if (!item) return Route.LIBRARY;
	return item.route === pathname || item === NAV_ITEMS.SETTINGS ? undefined : item.route;
}

export const HISTORY_PATH = `${Route.ACTIVITY}/history`;
export const AGENTS_PATH = `${Route.ACTIVITY}/agents`;

const NESTED_PAGE_LABELS: Record<string, string> = {
	[HISTORY_PATH]: 'History',
	[AGENTS_PATH]: 'Agents'
};

const BACK = 'Back';
/** Any origin works: only the path of the URL is read. */
const PATH_BASE = 'http://localhost';

export interface BackLink {
	href: string;
	label: string;
}

/**
 * The Back link of a page outside the nav: the previous in-app page, or fallback on a direct visit.
 * previous is a path with its query, such as "/library?kind=SERIES".
 */
export function backTarget(previous: string | undefined, fallback: Route): BackLink {
	const href = previous ?? fallback;
	const { pathname } = new URL(href, PATH_BASE);
	const name = NESTED_PAGE_LABELS[pathname] ?? navItemFor(pathname)?.label;
	return { href, label: name ? `${BACK} to ${name}` : BACK };
}

/** The pages behind the More tab on a phone. */
const MORE_TAB_ITEMS: Record<NavRole, NavItem[]> = {
	[NavRole.ADMIN]: [NAV_ITEMS.STORAGE, NAV_ITEMS.SETTINGS],
	[NavRole.FILE_MANAGER]: [],
	[NavRole.REQUESTER]: []
};

export function moreTabItemsFor(role: NavRole): NavItem[] {
	return MORE_TAB_ITEMS[role];
}

export const ROLE_LABELS: Record<NavRole, string> = {
	[NavRole.ADMIN]: 'Admin',
	[NavRole.FILE_MANAGER]: 'File manager',
	[NavRole.REQUESTER]: 'Requester'
};

const AVATAR_LETTERS = 2;

/** "ML" for "Maya Lin": the avatar text. */
export function initials(name: string): string {
	return name
		.trim()
		.split(/\s+/)
		.filter(Boolean)
		.slice(0, AVATAR_LETTERS)
		.map((word) => word[0].toUpperCase())
		.join('');
}

export interface BadgeStyle {
	tone: StatusTone;
	/** A dot says "something runs" without a count. */
	dot: boolean;
	/** The solid fill for the one count that alerts. Other counts use a soft tint. */
	solid: boolean;
}

/** One meaning per colour: red for problems, amber for pending requests, a teal dot for running work. */
export const BADGE_STYLES: Record<BadgeSource, BadgeStyle> = {
	[BadgeSource.ATTENTION]: { tone: StatusTone.ACTION, dot: false, solid: true },
	[BadgeSource.PENDING_REQUESTS]: { tone: StatusTone.WAITING, dot: false, solid: false },
	[BadgeSource.LIVE_JOBS]: { tone: StatusTone.PROCESSING, dot: true, solid: false }
};
