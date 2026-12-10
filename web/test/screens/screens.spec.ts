import { expect, test, type Locator, type Page, type TestInfo } from '@playwright/test';
import { FakeApi } from './fake-api';
import {
	FAILED_CHECK_REASON,
	LONG_REQUEST_REASON,
	ME,
	MOVIE_ID,
	NOW,
	SERIES_ID
} from './fake-data';
import { SETUP_ME } from './fake-data-settings';

const PHONE_PROJECT = 'phone';
const NARROWEST_PHONE_PX = 360;
const MIN_TOUCH_TARGET_PX = 40;

interface Screen {
	name: string;
	path: string;
	/** Steps after the page loads, such as opening a tab or a dialog. */
	open?: (page: Page, phone: boolean) => Promise<void>;
	/** Dialogs cover the viewport, so they are captured without scrolling the page. */
	viewportOnly?: boolean;
	/** Changes the fake API before the page loads. */
	prepare?: (api: FakeApi) => void;
}

/** Waits for an opening dialog's zoom, so sizes are measured at full scale. */
async function settleAnimations(target: Locator): Promise<void> {
	await target.evaluate((element) =>
		Promise.all(
			element
				.getAnimations({ subtree: true })
				.filter((animation) => animation.effect?.getTiming().iterations !== Infinity)
				.map((animation) => animation.finished)
		)
	);
}

const HERO_INTERACTIVE_SEARCH = 'Interactive search';
const SEASON_INTERACTIVE_SEARCH = 'Interactive search Season 1';
const EPISODE_INTERACTIVE_SEARCH = 'Interactive search S01E02';
const SEARCHES_PATH = '/api/acquisition/searches';

async function openInteractiveSearch(page: Page, button = HERO_INTERACTIVE_SEARCH): Promise<void> {
	await page.getByRole('button', { name: button, exact: true }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog).toBeVisible();
	await settleAnimations(dialog);
}

async function openTitleSearch(page: Page, phone: boolean): Promise<void> {
	if (phone) {
		await page.getByRole('button', { name: 'Search', exact: true }).click();
		await settleAnimations(page.getByRole('dialog'));
	} else {
		await page.getByRole('searchbox', { name: 'Search titles' }).click();
	}
	await expect(page.getByText('Trending this week')).toBeVisible();
}

/** The speed graphs draw from their second sample on; the fake speeds are steady, so later samples look the same. */
async function waitForSpeedGraphs(page: Page): Promise<void> {
	await expect(page.locator('[data-slot=sparkline] polyline')).toHaveCount(2, { timeout: 5_000 });
}

async function openActivityHistory(page: Page): Promise<void> {
	await waitForSpeedGraphs(page);
	await page.getByRole('button', { name: 'Full history' }).click();
	const sheet = page.getByRole('dialog');
	await expect(sheet).toBeVisible();
	await settleAnimations(sheet);
}

const DESIGN_SYSTEM_PATH = '/proposal-styles';

async function openConfirmDialog(page: Page): Promise<void> {
	await page.getByRole('button', { name: 'Delete files…' }).click();
	const dialog = page.getByRole('alertdialog');
	await expect(dialog).toBeVisible();
	await settleAnimations(dialog);
}

/** Settings and setup screens (stream W4). */
const DOWNLOADS_PATH = '/settings/downloads';
const UNSAVED_SEED_RATIO = '0';

async function editSeedRatio(page: Page): Promise<void> {
	await page.getByLabel('Ratio goal').fill(UNSAVED_SEED_RATIO);
	await expect(page.getByRole('region', { name: 'Unsaved changes' })).toBeVisible();
}

async function testProwlarr(page: Page): Promise<void> {
	await page
		.getByRole('region', { name: 'Prowlarr' })
		.getByRole('button', { name: 'Test' })
		.click();
	await expect(page.getByText("Magpie can't reach Prowlarr")).toBeVisible();
}

async function openRemoveFolder(page: Page): Promise<void> {
	await page.getByRole('button', { name: 'Remove' }).last().click();
	const dialog = page.getByRole('alertdialog');
	await expect(dialog).toBeVisible();
	await settleAnimations(dialog);
}

async function failQbittorrent(page: Page): Promise<void> {
	await page.getByRole('button', { name: 'Test and continue' }).click();
	await expect(page.getByRole('button', { name: 'Test again' })).toBeVisible();
}

function resumeSetup(fake: FakeApi): void {
	fake.me = SETUP_ME;
}

const SETTINGS_SCREENS: Screen[] = [
	{ name: 'settings-downloads', path: DOWNLOADS_PATH },
	{ name: 'settings-unsaved', path: DOWNLOADS_PATH, open: editSeedRatio },
	{ name: 'settings-connections', path: '/settings/connections', open: testProwlarr },
	{
		name: 'settings-remove-folder',
		path: '/settings/library',
		open: openRemoveFolder,
		viewportOnly: true
	},
	{ name: 'settings-notifications', path: '/settings/notifications' },
	{ name: 'setup-resume', path: '/setup', prepare: resumeSetup, open: failQbittorrent }
];

const SCREENS: Screen[] = [
	{ name: 'home', path: '/' },
	{ name: 'movie-title', path: `/titles/${MOVIE_ID}` },
	{ name: 'series-title', path: `/titles/${SERIES_ID}` },
	{ name: 'movies', path: '/movies' },
	{ name: 'tv', path: '/tv' },
	{ name: 'requests', path: '/requests' },
	{ name: 'requests-issues', path: '/requests?tab=issues' },
	{ name: 'issue-thread', path: '/requests?issue=I1', viewportOnly: true },
	{ name: 'activity', path: '/activity', open: waitForSpeedGraphs },
	{
		name: 'activity-history',
		path: '/activity',
		open: openActivityHistory,
		viewportOnly: true
	},
	{ name: 'settings', path: '/settings/indexers' },
	{ name: 'settings-transcode', path: '/settings/transcode' },
	...SETTINGS_SCREENS,
	{
		name: 'interactive-search',
		path: `/titles/${MOVIE_ID}`,
		open: (page) => openInteractiveSearch(page),
		viewportOnly: true
	},
	{
		name: 'interactive-search-season',
		path: `/titles/${SERIES_ID}`,
		open: (page) => openInteractiveSearch(page, SEASON_INTERACTIVE_SEARCH),
		viewportOnly: true
	},
	{ name: 'title-search', path: '/', open: openTitleSearch, viewportOnly: true },
	{ name: 'design-system', path: DESIGN_SYSTEM_PATH },
	{
		name: 'confirm-dialog',
		path: DESIGN_SYSTEM_PATH,
		open: openConfirmDialog,
		viewportOnly: true
	}
];

function isPhone(info: TestInfo): boolean {
	return info.project.name === PHONE_PROJECT;
}

async function visit(page: Page, path: string): Promise<void> {
	await page.goto(path);
	await page.waitForLoadState('networkidle');
}

async function expectTouchSized(target: Locator): Promise<void> {
	const box = await target.boundingBox();
	expect(box?.height).toBeGreaterThanOrEqual(MIN_TOUCH_TARGET_PX);
}

let api: FakeApi;

test.beforeEach(async ({ page }) => {
	api = new FakeApi();
	await page.clock.setFixedTime(new Date(NOW));
	await api.install(page);
});

test.afterEach(() => {
	expect(api.unhandled, 'requests the fake API has no answer for').toEqual([]);
});

for (const screen of SCREENS) {
	test(`${screen.name} matches its screenshot`, async ({ page }, info) => {
		screen.prepare?.(api);
		await visit(page, screen.path);
		await screen.open?.(page, isPhone(info));
		await page.waitForLoadState('networkidle');
		await expect(page).toHaveScreenshot(`${screen.name}.png`, {
			fullPage: !screen.viewportOnly
		});
	});
}

test('leaving a title page by a link loads the next page', async ({ page }) => {
	const errors: Error[] = [];
	page.on('pageerror', (error) => errors.push(error));
	await visit(page, `/titles/${MOVIE_ID}`);

	await page.locator('a[href="/tv"]:visible').first().click();
	await expect(page).toHaveURL('/tv');
	await expect(page.getByText('Severance').first()).toBeVisible();

	await page
		.getByRole('link', { name: /Severance/ })
		.first()
		.click();
	await expect(page).toHaveURL(`/titles/${SERIES_ID}`);
	await expect(page.getByRole('heading', { name: 'Severance' }).first()).toBeVisible();

	await page.locator('a[href="/"]:visible').first().click();
	await expect(page).toHaveURL('/');
	await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
	expect(errors).toEqual([]);
});

test('a series searches interactively by season or episode, not from the hero', async ({
	page
}) => {
	await visit(page, `/titles/${SERIES_ID}`);
	await expect(
		page.getByRole('button', { name: HERO_INTERACTIVE_SEARCH, exact: true })
	).toHaveCount(0);

	const started = page.waitForRequest(
		(request) => request.method() === 'POST' && new URL(request.url()).pathname === SEARCHES_PATH
	);
	await openInteractiveSearch(page, EPISODE_INTERACTIVE_SEARCH);

	expect((await started).postDataJSON()).toEqual({
		title: SERIES_ID,
		episodes: [`${SERIES_ID}-S1E2`],
		interactive: true
	});
	await expect(page.getByRole('heading', { name: 'Search · Severance S01E02' })).toBeVisible();
});

test('the tracker pill opens a list of trackers on tap', async ({ page }, info) => {
	test.skip(!isPhone(info), 'phones have no hover');
	await visit(page, `/titles/${MOVIE_ID}`);
	await openInteractiveSearch(page);
	await page.getByRole('button', { name: /Tracker status/ }).tap();
	await expect(page.getByText('PassThePopcorn')).toBeVisible();
	await expect(page).toHaveScreenshot('interactive-search-trackers.png');
});

test('no screen scrolls sideways at 360 px', async ({ page }, info) => {
	test.skip(!isPhone(info), 'phone layout only');
	await page.setViewportSize({
		width: NARROWEST_PHONE_PX,
		height: page.viewportSize()?.height ?? 0
	});
	for (const screen of SCREENS) {
		api.me = ME;
		screen.prepare?.(api);
		await visit(page, screen.path);
		await screen.open?.(page, true);
		const overflow = await page.evaluate(
			() => document.documentElement.scrollWidth - document.documentElement.clientWidth
		);
		expect(overflow, screen.name).toBe(0);
	}
});

test('nav tabs, primary actions and grab buttons are touch sized', async ({ page }, info) => {
	test.skip(!isPhone(info), 'phone layout only');
	await visit(page, '/requests');
	for (const tab of await page.getByRole('navigation', { name: 'Main' }).getByRole('link').all()) {
		await expectTouchSized(tab);
	}
	await expectTouchSized(page.getByRole('button', { name: 'Approve' }).first());
	await expectTouchSized(page.getByRole('button', { name: 'Decline' }).first());

	await visit(page, `/titles/${MOVIE_ID}`);
	await expectTouchSized(page.getByRole('button', { name: 'Search', exact: true }).last());
	await openInteractiveSearch(page);
	await page.getByRole('dialog').getByRole('listitem').first().getByRole('button').first().tap();
	await expectTouchSized(page.getByRole('button', { name: 'Grab' }).first());
});

test('the phone search opens full screen with the input focused', async ({ page }, info) => {
	test.skip(!isPhone(info), 'phone layout only');
	await visit(page, '/');
	await openTitleSearch(page, true);
	await expect(page.getByRole('dialog').getByRole('searchbox')).toBeFocused();
	await expect(page.getByRole('button', { name: 'Close search' })).toBeVisible();
});

test('a tap on a status icon shows its label and detail', async ({ page }) => {
	await visit(page, DESIGN_SYSTEM_PATH);
	await page.getByRole('button', { name: 'Import failed' }).tap();
	const details = page.locator('[data-slot=detail-popover]');
	await expect(details).toContainText('Import failed');
	await expect(details).toContainText('No video file in the download folder.');
});

test('the processing icon stops turning under reduced motion', async ({ page }) => {
	await page.emulateMedia({ reducedMotion: 'reduce' });
	await visit(page, DESIGN_SYSTEM_PATH);
	const spinner = page.getByRole('button', { name: 'Processing' }).locator('svg');
	expect(await spinner.evaluate((icon) => getComputedStyle(icon).animationName)).toBe('none');

	await page.emulateMedia({ reducedMotion: 'no-preference' });
	expect(await spinner.evaluate((icon) => getComputedStyle(icon).animationName)).toBe('spin');
});

test('Undo appears in the toast after an action that can be undone', async ({ page }) => {
	await visit(page, DESIGN_SYSTEM_PATH);
	await page.getByRole('button', { name: 'Dismiss with Undo' }).click();
	await expect(page.getByRole('button', { name: 'Undo', exact: true })).toBeVisible();
});

test('a tap on a failed agent check shows the reason', async ({ page }) => {
	await visit(page, '/activity/agents');
	await page.getByRole('button', { name: 'HEVC 10: failed' }).first().tap();
	await expect(page.locator('[data-slot=detail-popover]')).toContainText(FAILED_CHECK_REASON);
});

test('a tap on a request reason shows the full text', async ({ page }) => {
	await visit(page, '/requests');
	await page.getByRole('button', { name: LONG_REQUEST_REASON }).first().tap();
	await expect(page.locator('[data-slot=detail-popover]')).toContainText(LONG_REQUEST_REASON);
});

test('the phone avatar menu has Settings and Sign out', async ({ page }, info) => {
	test.skip(!isPhone(info), 'phone layout only');
	await visit(page, '/');
	await page.getByRole('button', { name: 'Account menu' }).click();
	await expect(page.getByRole('menuitem', { name: 'Settings' })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Sign out' })).toBeVisible();
});
