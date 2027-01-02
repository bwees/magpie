import { describe, expect, it } from 'vitest';
import {
	ACCOUNT_PATH,
	BOTTOM_TABS,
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
	isAdminOnly,
	moreTabItemsFor,
	navItemFor,
	parentOf,
	sidebarGroupsFor
} from './nav';

describe('isAdminOnly', () => {
	it('keeps the library, activity and settings for admins', () => {
		for (const path of ['/library', '/storage', '/activity', '/settings/users']) {
			expect(isAdminOnly(path)).toBe(true);
		}
	});

	it('leaves Home, Requests, title pages and personal settings to everyone', () => {
		for (const path of [
			'/',
			'/requests',
			'/titles/42',
			'/settings',
			ACCOUNT_PATH,
			NOTIFICATION_SETTINGS_PATH
		]) {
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
		expect(navItemFor('/settings/quality')).toBe(NAV_ITEMS.SETTINGS);
	});

	it('does not treat every path as Home', () => {
		expect(navItemFor('/titles/42')).toBeUndefined();
	});

	it('does not match a route that only shares a prefix', () => {
		expect(navItemFor('/libraryish')).toBeUndefined();
	});
});

describe('navigation layout', () => {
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
});

describe('backTarget', () => {
	it('names the previous in-app page and links to it with its query', () => {
		expect(backTarget('/library?sort=SIZE', Route.HOME)).toEqual({
			href: '/library?sort=SIZE',
			label: 'Back to Library'
		});
		expect(backTarget('/activity/history', Route.LIBRARY)).toEqual({
			href: '/activity/history',
			label: 'Back to History'
		});
	});

	it('uses the fallback on a direct visit', () => {
		expect(backTarget(undefined, Route.LIBRARY)).toEqual({
			href: Route.LIBRARY,
			label: 'Back to Library'
		});
	});

	it('says Back for a previous page outside the nav, such as another title', () => {
		expect(backTarget('/titles/T2', Route.LIBRARY)).toEqual({ href: '/titles/T2', label: 'Back' });
	});
});

describe('parentOf', () => {
	it('gives the page above a nested page or a title, and none for a nav page or Settings', () => {
		expect(parentOf('/activity/agents')).toBe(Route.ACTIVITY);
		expect(parentOf('/titles/T1')).toBe(Route.LIBRARY);
		expect(parentOf('/activity')).toBeUndefined();
		expect(parentOf('/settings/users')).toBeUndefined();
	});
});

describe('moreTabItemsFor', () => {
	it('gives an admin on a phone Storage and Settings, which the bottom tabs leave out', () => {
		expect(moreTabItemsFor(NavRole.ADMIN)).toEqual([NAV_ITEMS.STORAGE, NAV_ITEMS.SETTINGS]);
		expect(moreTabItemsFor(NavRole.REQUESTER)).toEqual([]);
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
