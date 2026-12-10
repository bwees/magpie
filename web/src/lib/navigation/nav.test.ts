import { describe, expect, it } from 'vitest';
import { StatusTone } from '$lib/components/status';
import {
	BADGE_STYLES,
	BOTTOM_TABS,
	BadgeSource,
	NAV_ITEMS,
	NavRole,
	NOTIFICATION_SETTINGS_PATH,
	Route,
	SEARCH_TAB,
	SIDEBAR_GROUPS,
	backTarget,
	bottomTabsFor,
	initials,
	isActionTab,
	phoneMenuItemsFor,
	isAdminOnly,
	navItemFor,
	sidebarGroupsFor
} from './nav';

describe('isAdminOnly', () => {
	it('keeps the library, activity and settings for admins', () => {
		for (const path of [
			'/movies',
			'/tv/12',
			'/storage',
			'/activity',
			'/settings',
			'/settings/users'
		]) {
			expect(isAdminOnly(path)).toBe(true);
		}
	});

	it('leaves Home, Requests, title pages and notification settings to everyone', () => {
		for (const path of ['/', '/requests', '/titles/42', NOTIFICATION_SETTINGS_PATH]) {
			expect(isAdminOnly(path)).toBe(false);
		}
	});
});

describe('navItemFor', () => {
	it('matches each nav route exactly', () => {
		for (const item of Object.values(NAV_ITEMS)) {
			expect(navItemFor(item.route)).toBe(item);
		}
	});

	it('keeps nested pages under their section', () => {
		expect(navItemFor('/settings/general')).toBe(NAV_ITEMS.SETTINGS);
	});

	it('does not treat every path as Home', () => {
		expect(navItemFor('/titles/42')).toBeUndefined();
	});

	it('does not match a route that only shares a prefix', () => {
		expect(navItemFor('/tvshows')).toBeUndefined();
	});
});

describe('navigation layout', () => {
	it('groups the sidebar as Browse, Library, System', () => {
		expect(SIDEBAR_GROUPS.map((group) => [group.label, group.items.map((i) => i.label)])).toEqual([
			['Browse', ['Home', 'Requests']],
			['Library', ['Movies', 'TV']],
			['System', ['Activity', 'Storage', 'Settings']]
		]);
	});

	it('gives requesters Home and Requests, with Search between them on phones', () => {
		expect(
			sidebarGroupsFor(NavRole.REQUESTER).flatMap((group) => group.items.map((i) => i.label))
		).toEqual(['Home', 'Requests']);
		expect(bottomTabsFor(NavRole.REQUESTER).map((tab) => tab.label)).toEqual([
			'Home',
			'Search',
			'Requests'
		]);
		expect(bottomTabsFor(NavRole.REQUESTER).filter(isActionTab)).toEqual([SEARCH_TAB]);
		expect(sidebarGroupsFor(NavRole.ADMIN)).toBe(SIDEBAR_GROUPS);
		expect(bottomTabsFor(NavRole.ADMIN)).toBe(BOTTOM_TABS);
	});

	it('adds Activity for file managers', () => {
		expect(
			sidebarGroupsFor(NavRole.FILE_MANAGER).flatMap((group) => group.items.map((i) => i.label))
		).toEqual(['Home', 'Requests', 'Activity']);
		expect(bottomTabsFor(NavRole.FILE_MANAGER).map((tab) => tab.label)).toEqual([
			'Home',
			'Search',
			'Requests',
			'Activity'
		]);
	});

	it('puts five tabs on phones and leaves Settings to the avatar menu', () => {
		expect(BOTTOM_TABS.map((tab) => tab.label)).toEqual([
			'Home',
			'Movies',
			'TV',
			'Requests',
			'Activity'
		]);
	});
});

describe('backTarget', () => {
	it('names the previous in-app page and links to it with its query', () => {
		expect(backTarget('/tv?sort=NAME', Route.MOVIES)).toEqual({
			href: '/tv?sort=NAME',
			label: 'Back to TV'
		});
		expect(backTarget('/activity/history', Route.MOVIES)).toEqual({
			href: '/activity/history',
			label: 'Back to Activity'
		});
	});

	it('uses the fallback on a direct visit', () => {
		expect(backTarget(undefined, Route.TV)).toEqual({ href: Route.TV, label: 'Back to TV' });
	});

	it('says Back for a previous page outside the nav, such as another title', () => {
		expect(backTarget('/titles/T2', Route.MOVIES)).toEqual({ href: '/titles/T2', label: 'Back' });
	});
});

describe('phoneMenuItemsFor', () => {
	it('gives an admin on a phone Storage and Settings, which the bottom tabs leave out', () => {
		expect(phoneMenuItemsFor(NavRole.ADMIN)).toEqual([NAV_ITEMS.STORAGE, NAV_ITEMS.SETTINGS]);
		expect(phoneMenuItemsFor(NavRole.REQUESTER)).toEqual([]);
	});
});

describe('initials', () => {
	it('takes the first letter of the first two words', () => {
		expect(initials('Maya Lin')).toBe('ML');
		expect(initials('brandon')).toBe('B');
		expect(initials('  Ana  María  Ruiz ')).toBe('AM');
		expect(initials('')).toBe('');
	});
});

describe('badges', () => {
	it('shows a red count on Home, an amber count on Requests and a teal dot on Activity', () => {
		expect(NAV_ITEMS.HOME.badge).toBe(BadgeSource.ATTENTION);
		expect(BADGE_STYLES[BadgeSource.ATTENTION].dot).toBe(false);
		expect(BADGE_STYLES[BadgeSource.LIVE_JOBS].dot).toBe(true);
		expect(BADGE_STYLES[BadgeSource.PENDING_REQUESTS].tone).toBe(StatusTone.WAITING);
	});
});
