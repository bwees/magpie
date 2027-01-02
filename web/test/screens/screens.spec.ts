import { expect, test, type Locator, type Page, type TestInfo } from '@playwright/test';
import { FakeApi } from './fake-api';
import {
	FAILED_CHECK_REASON,
	LONG_REQUEST_REASON,
	MOVIE_ID,
	NOW,
	SERIES_ID,
	W3_DOWNLOAD_PERCENT,
	W1_OPPENHEIMER_ID,
	W1_REQUEST_SEASONS
} from './fake-data';
import { SETUP_ME } from './fake-data-settings';
import { LIVE_OPEN_PACKETS, LIVE_PATH } from './fake-socket';

const PHONE_PROJECT = 'phone';
const NARROWEST_PHONE_PX = 360;
const MIN_TOUCH_TARGET_PX = 40;

interface Screen {
	name: string;
	path: string;
	/** Steps after the page loads, such as opening a tab or a dialog. */
	open?: (page: Page, phone: boolean) => Promise<void>;
	/** Signs in as a requester with no file permissions, in place of the admin. */
	requester?: boolean;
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

/** The menus that hold the interactive search: the movie header's, and a season or episode row's. */
const MOVIE_RELEASE_MENU = 'Find a release';
const SEASON_MENU = 'Actions for Season 1';
const EPISODE_MENU = 'Actions for S02E02';
const INTERACTIVE_SEARCH = 'Choose a release…';
const SEARCHES_PATH = '/api/acquisition/searches';

async function openInteractiveSearch(page: Page, menu = MOVIE_RELEASE_MENU): Promise<void> {
	await page.getByRole('button', { name: menu, exact: true }).click();
	await page.getByRole('menuitem', { name: INTERACTIVE_SEARCH }).click();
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

async function openBell(page: Page): Promise<void> {
	await page.getByRole('button', { name: /^Notifications/ }).click();
	const bell = page.locator('[data-slot=popover-content]');
	await expect(bell.locator('[data-slot=resolved-chip]')).toBeVisible();
	await settleAnimations(bell);
}

const PROBLEM_MENU = 'More for basement-gpu';

async function openProblemMenu(page: Page): Promise<void> {
	await page.getByRole('button', { name: PROBLEM_MENU }).click();
	const menu = page.getByRole('menu');
	await expect(menu).toBeVisible();
	await settleAnimations(menu);
}

const FIRST_AIR_DATE = 'Sep 19, 2026';
const FAILED_EPISODE_STATUS = 'S02E01: Subtitles failed';

/** Opens the step details of the episode whose Spanish subtitle search failed. */
async function openStepDetails(page: Page): Promise<void> {
	await page.getByRole('button', { name: FAILED_EPISODE_STATUS }).click();
	await expect(page.locator('[data-slot=detail-popover]')).toBeVisible();
}

async function openTitleSettings(page: Page): Promise<void> {
	await page.getByRole('tab', { name: 'Settings' }).click();
	await expect(page.getByRole('region', { name: 'Danger zone' })).toBeVisible();
}

async function openSeasonRequest(page: Page): Promise<void> {
	await page.getByRole('button', { name: 'Request seasons' }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog.getByRole('checkbox')).toHaveCount(W1_REQUEST_SEASONS.seasons.length);
	await settleAnimations(dialog);
}

/** Settings and setup screens. */
const SETTINGS_PATH = '/settings';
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
		open: openRemoveFolder
	},
	{ name: 'setup-resume', path: '/setup', prepare: resumeSetup, open: failQbittorrent }
];

/** Opens the form of the destination whose last send failed. */
async function openDestination(page: Page): Promise<void> {
	await page.getByRole('button', { name: 'Edit Discord' }).click();
	await expect(page.getByRole('button', { name: 'Send test' })).toBeVisible();
}

const SCREENS: Screen[] = [
	{ name: 'home', path: '/' },
	{ name: 'movie-title', path: `/titles/${MOVIE_ID}` },
	{ name: 'series-title', path: `/titles/${SERIES_ID}` },
	{ name: 'library', path: '/library' },
	{ name: 'requests', path: '/requests' },
	{ name: 'storage', path: '/storage' },
	{ name: 'requests-issues', path: '/requests?tab=issues' },
	{ name: 'issue-thread', path: '/requests?issue=I1' },
	{ name: 'activity', path: '/activity' },
	{ name: 'activity-history', path: '/activity/history' },
	{ name: 'agents', path: '/activity/agents' },
	{ name: 'bell', path: '/', open: openBell },
	{ name: 'needs-you-menu', path: '/activity', open: openProblemMenu },
	{ name: 'settings', path: SETTINGS_PATH },
	...SETTINGS_SCREENS,
	{
		name: 'interactive-search',
		path: `/titles/${MOVIE_ID}`,
		open: (page) => openInteractiveSearch(page)
	},
	{
		name: 'interactive-search-season',
		path: `/titles/${SERIES_ID}`,
		open: (page) => openInteractiveSearch(page, SEASON_MENU)
	},
	{ name: 'movie-progress', path: `/titles/${W1_OPPENHEIMER_ID}` },
	{ name: 'series-title-requester', path: `/titles/${SERIES_ID}`, requester: true },
	{ name: 'step-details', path: `/titles/${SERIES_ID}`, open: openStepDetails },
	{ name: 'title-settings', path: `/titles/${SERIES_ID}`, open: openTitleSettings },
	{
		name: 'season-request',
		path: `/titles/${SERIES_ID}`,
		requester: true,
		open: openSeasonRequest
	},
	{ name: 'title-search', path: '/', open: openTitleSearch },
	{ name: 'requester-home', path: '/', requester: true },
	{ name: 'notification-destinations', path: '/settings/notifications' },
	{
		name: 'notification-destination-edit',
		path: '/settings/notifications',
		open: openDestination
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

test('leaving a title page by a link loads the next page', async ({ page }) => {
	const errors: Error[] = [];
	page.on('pageerror', (error) => errors.push(error));
	await visit(page, `/titles/${MOVIE_ID}`);

	await page.locator('a[href="/library"]:visible').first().click();
	await expect(page).toHaveURL('/library');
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
	await expect(page.getByRole('button', { name: MOVIE_RELEASE_MENU, exact: true })).toHaveCount(0);

	const started = page.waitForRequest(
		(request) => request.method() === 'POST' && new URL(request.url()).pathname === SEARCHES_PATH
	);
	await openInteractiveSearch(page, EPISODE_MENU);

	expect((await started).postDataJSON()).toEqual({
		title: SERIES_ID,
		episodes: [`${SERIES_ID}-S2E2`],
		interactive: true
	});
	await expect(page.getByRole('heading', { name: 'Search · Severance S02E02' })).toBeVisible();
});

test('the tracker pill opens a list of trackers on tap', async ({ page }, info) => {
	test.skip(!isPhone(info), 'phones have no hover');
	await visit(page, `/titles/${MOVIE_ID}`);
	await openInteractiveSearch(page);
	await page.getByRole('button', { name: /Tracker status/ }).tap();
	await expect(page.getByText('PassThePopcorn')).toBeVisible();
});

/** How far the page, or the widest table in it, goes past its visible width. */
function sidewaysOverflow(page: Page): Promise<number> {
	return page.evaluate(() =>
		Math.max(
			...[
				document.documentElement,
				...document.querySelectorAll('[data-slot=table-container]')
			].map((element) => element.scrollWidth - element.clientWidth)
		)
	);
}

test('no screen scrolls sideways at 360 px', async ({ page }, info) => {
	test.skip(!isPhone(info), 'phone layout only');
	// One test visits every screen, so it needs more than the default time.
	test.slow();
	await page.setViewportSize({
		width: NARROWEST_PHONE_PX,
		height: page.viewportSize()?.height ?? 0
	});
	for (const screen of SCREENS) {
		api.signIn(screen.requester ?? false);
		screen.prepare?.(api);
		await visit(page, screen.path);
		await screen.open?.(page, true);
		expect(await sidewaysOverflow(page), screen.name).toBe(0);
	}
});

/** Together these letters match each setting. */
const SEARCH_LETTERS = ['a', 'e', 'i', 'o'];

test('each settings page fits and has the settings that the search finds', async ({ page }) => {
	test.slow();
	await visit(page, SETTINGS_PATH);
	const nav = page.getByRole('navigation', { name: 'Settings sections' });
	const found = new Map<string, Set<string>>();
	for (const letter of SEARCH_LETTERS) {
		await nav.getByRole('searchbox').fill(letter);
		for (const link of await nav.getByRole('link').all()) {
			const [path, id] = ((await link.getAttribute('href')) ?? '').split('#');
			const ids = found.get(path) ?? new Set();
			found.set(path, id ? ids.add(id) : ids);
		}
	}
	expect(found.size).toBeGreaterThan(1);
	for (const [path, ids] of found) {
		await visit(page, path);
		for (const id of ids) await expect(page.locator(`[id="${id}"]`), `${path}#${id}`).toBeVisible();
		expect(await sidewaysOverflow(page), path).toBe(0);
	}
});

test('the settings search opens a setting on its page', async ({ page }) => {
	await visit(page, SETTINGS_PATH);
	await page.getByRole('searchbox', { name: 'Search settings' }).fill('unwatched');
	await page.getByRole('link', { name: 'Storage suggestions' }).click();
	await expect(page).toHaveURL('/settings/library#storage-suggestions');
	await expect(page.getByRole('heading', { name: 'Storage suggestions' })).toBeInViewport();
});

test('a requester sees only the personal settings, and the old links still work', async ({
	page
}) => {
	api.signIn(true);
	await visit(page, SETTINGS_PATH);
	const nav = page.getByRole('navigation', { name: 'Settings sections' });
	await expect(nav.getByRole('link')).toHaveText(['Account', 'Notifications']);

	api.signIn(false);
	await visit(page, '/settings/general');
	await expect(page).toHaveURL(SETTINGS_PATH);
	await visit(page, '/settings/general/import');
	await expect(page).toHaveURL('/settings/library/import');
});

test('nav tabs, primary actions and grab buttons are touch sized', async ({ page }, info) => {
	test.skip(!isPhone(info), 'phone layout only');
	await visit(page, '/requests');
	for (const tab of await page.getByRole('navigation', { name: 'Main' }).getByRole('link').all()) {
		await expectTouchSized(tab);
	}
	await expectTouchSized(page.getByRole('button', { name: 'Approve', exact: true }).first());
	await expectTouchSized(page.getByRole('button', { name: 'Decline', exact: true }).first());

	await visit(page, `/titles/${MOVIE_ID}`);
	await expectTouchSized(page.getByRole('button', { name: MOVIE_RELEASE_MENU }));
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

test('the processing icon stops turning under reduced motion', async ({ page }) => {
	await page.emulateMedia({ reducedMotion: 'reduce' });
	await visit(page, '/library');
	const spinner = page.getByRole('button', { name: 'Processing' }).first().locator('svg');
	expect(await spinner.evaluate((icon) => getComputedStyle(icon).animationName)).toBe('none');

	await page.emulateMedia({ reducedMotion: 'no-preference' });
	expect(await spinner.evaluate((icon) => getComputedStyle(icon).animationName)).toBe('spin');
});

const DOWNLOAD_LABEL = `Downloading ${W3_DOWNLOAD_PERCENT}%`;

const DETAIL_TAPS = [
	{
		what: 'a failed agent check shows the reason',
		path: '/activity/agents',
		button: 'HEVC 10: failed',
		shows: FAILED_CHECK_REASON
	},
	{
		what: 'a request reason shows the full text',
		path: '/requests',
		button: LONG_REQUEST_REASON,
		shows: LONG_REQUEST_REASON
	},
	{
		what: 'a library status icon shows the stage and the download percent',
		path: '/library',
		button: DOWNLOAD_LABEL,
		shows: DOWNLOAD_LABEL
	}
];

for (const { what, path, button, shows } of DETAIL_TAPS) {
	test(`a tap on ${what}`, async ({ page }) => {
		await visit(page, path);
		await page.getByRole('button', { name: button }).first().tap();
		await expect(page.locator('[data-slot=detail-popover]')).toContainText(shows);
	});
}

test('the phone More tab opens Storage and Settings', async ({ page }, info) => {
	test.skip(!isPhone(info), 'phone layout only');
	await visit(page, '/');
	await page.getByRole('button', { name: 'More', exact: true }).click();
	await expect(page.getByRole('menuitem', { name: 'Settings' })).toBeVisible();
	await page.getByRole('menuitem', { name: 'Storage' }).click();
	await expect(page).toHaveURL('/storage');
});

test('an old page link opens the library on its kind', async ({ page }) => {
	await visit(page, '/tv');
	await expect(page).toHaveURL('/library?kind=SERIES');
	await expect(page.getByRole('tab', { name: /^TV/ })).toHaveAttribute('aria-selected', 'true');
	await expect(page.getByRole('button', { name: /episodes? missing/ }).first()).toBeVisible();
});

test('the library find opens the first match, and Back returns to it', async ({ page }) => {
	await visit(page, '/library');
	const find = page.getByRole('searchbox', { name: 'Find in your library' });
	await find.fill('sever');
	await find.press('Enter');
	await expect(page).toHaveURL(`/titles/${SERIES_ID}`);
	await page.goBack();
	await expect(find).toHaveValue('sever');

	await find.fill('no such title');
	await expect(page.getByRole('button', { name: /^Search TMDB/ })).toBeVisible();
});

const REQUESTS_PATH = '/api/requests';
const SEASON_REQUEST_MONITORED = 1;
const SEASON_REQUEST_FREE = 2;

test('a phone puts the air date under the episode title and the status beside it', async ({
	page
}, info) => {
	test.skip(!isPhone(info), 'phone layout only');
	await visit(page, `/titles/${SERIES_ID}`);
	const title = await page.getByText('Good News About Hell').first().boundingBox();
	const date = await page.getByText(FIRST_AIR_DATE).first().boundingBox();
	const icon = await page.getByRole('button', { name: FAILED_EPISODE_STATUS }).boundingBox();
	const titleBottom = (title?.y ?? 0) + (title?.height ?? 0);
	expect(date?.y ?? 0).toBeGreaterThanOrEqual(titleBottom);
	expect(icon?.y ?? Infinity).toBeLessThan(titleBottom);
});

test('a requester sees no admin or file controls on a title (LB05)', async ({ page }) => {
	api.signIn(true);
	await visit(page, `/titles/${SERIES_ID}`);
	await expect(page.getByRole('tab', { name: 'Settings' })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Search now' })).toHaveCount(0);
	await expect(page.getByRole('button', { name: SEASON_MENU })).toHaveCount(0);

	await page.getByRole('button', { name: EPISODE_MENU }).click();
	await expect(page.getByRole('menuitem', { name: 'Report issue' })).toBeVisible();
	await expect(page.getByRole('menuitemcheckbox', { name: 'Monitored' })).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: INTERACTIVE_SEARCH })).toHaveCount(0);
});

test('a requester asks for a season that Magpie does not monitor (LB02)', async ({ page }) => {
	api.signIn(true);
	await visit(page, `/titles/${SERIES_ID}`);
	await openSeasonRequest(page);
	const dialog = page.getByRole('dialog');
	await expect(
		dialog.getByRole('checkbox', { name: `Season ${SEASON_REQUEST_MONITORED}` })
	).toBeDisabled();
	await expect(dialog.getByText('Monitored', { exact: true })).toBeVisible();
	await expect(dialog.getByText('Requested', { exact: true })).toBeVisible();

	const sent = page.waitForRequest(
		(request) => request.method() === 'POST' && new URL(request.url()).pathname === REQUESTS_PATH
	);
	await dialog.getByRole('checkbox', { name: `Season ${SEASON_REQUEST_FREE}` }).click();
	await dialog.getByRole('button', { name: 'Request', exact: true }).click();
	expect((await sent).postDataJSON()).toMatchObject({ seasons: [SEASON_REQUEST_FREE] });
});

test('Remove title asks first, and Cancel keeps the title', async ({ page }) => {
	await visit(page, `/titles/${SERIES_ID}`);
	await openTitleSettings(page);
	await page.getByRole('button', { name: 'Remove title…' }).click();
	const confirm = page.getByRole('alertdialog');
	await expect(confirm).toContainText('Delete Severance?');
	await confirm.getByRole('button', { name: 'Cancel' }).click();
	await expect(confirm).toHaveCount(0);
});

test('Home has no Clear, and a request row has no Dismiss', async ({ page }) => {
	await visit(page, '/');
	await expect(page.getByRole('button', { name: 'Clear' })).toHaveCount(0);
	await page.getByRole('button', { name: 'More for Severance' }).click();
	await expect(page.getByRole('menuitem', { name: 'Snooze 1 day' })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Dismiss' })).toHaveCount(0);
});

test('dismissing a problem asks the server and offers Undo', async ({ page }) => {
	await visit(page, '/activity');
	const dismissed = page.waitForRequest(
		(request) =>
			request.method() === 'POST' &&
			new URL(request.url()).pathname === '/api/activity/attention/A3/dismiss'
	);
	await page.getByRole('button', { name: PROBLEM_MENU }).click();
	await page.getByRole('menuitem', { name: 'Dismiss' }).click();
	await dismissed;
	await expect(page.getByRole('button', { name: 'Undo', exact: true })).toBeVisible();
});

test('Back on a title page names and links the page the user came from', async ({ page }) => {
	await visit(page, `/titles/${SERIES_ID}`);
	await expect(page.getByRole('link', { name: 'Back to Library' })).toBeVisible();

	await visit(page, '/activity');
	await page.locator(`a[href="/titles/S3"]:visible`).first().click();
	await page.getByRole('link', { name: 'Back to Activity' }).click();
	await expect(page).toHaveURL('/activity');
});

test('the Back link keeps the place in the library', async ({ page }) => {
	await visit(page, '/library');
	const last = page.locator('a[href^="/titles/"]').last();
	await last.scrollIntoViewIfNeeded();
	const place = await page.evaluate(() => scrollY);
	await last.click();
	await page.getByRole('link', { name: 'Back to Library' }).click();
	await expect(page).toHaveURL('/library');
	await expect.poll(() => page.evaluate(() => scrollY)).toBe(place);
});

test('Back returns to the filters of the Requests page', async ({ page }, info) => {
	test.skip(isPhone(info), 'a phone has a select');
	await visit(page, '/requests');
	await page.getByRole('button', { name: /^Declined/ }).click();
	await page.getByRole('tab', { name: /^Issues/ }).click();
	await visit(page, '/storage');
	await page.goBack();
	await page.getByRole('tab', { name: /^Requests/ }).click();
	await expect(page.getByRole('button', { name: /^Declined/, pressed: true })).toBeVisible();
});

test('the History page keeps its filter in the link', async ({ page }, info) => {
	test.skip(isPhone(info), 'a phone has a select');
	await visit(page, '/activity/history?category=SYSTEM');
	await expect(page.getByRole('button', { name: 'System', pressed: true })).toBeVisible();
	await page.getByRole('button', { name: 'Subtitles' }).click();
	await expect(page).toHaveURL('/activity/history?category=SUBTITLES');
});

test('"/" moves the focus to the search', async ({ page }, info) => {
	test.skip(isPhone(info), 'the phone search is a button');
	await visit(page, '/activity');
	await page.keyboard.press('/');
	await expect(page.getByRole('searchbox', { name: 'Search titles' })).toBeFocused();
});

const W5_LAST_QUEUED_JOB = 'Severance S01E12';

test('the GPU queue pages on the server and reaches the last queued job (HA06)', async ({
	page
}) => {
	await visit(page, '/activity');
	await page.getByRole('button', { name: 'Show all: GPU queue' }).click();
	const sheet = page.getByRole('dialog');
	await expect(sheet.getByText('Page 1 of 2')).toBeVisible();
	const nextPage = page.waitForRequest((request) =>
		new URL(request.url()).search.includes('offset=10')
	);
	await sheet.getByRole('button', { name: 'Next page' }).click();
	await nextPage;
	await expect(sheet.getByText(W5_LAST_QUEUED_JOB)).toBeVisible();
});

test('Remove on a download keeps the data unless the user chooses to delete it (HA01)', async ({
	page
}) => {
	await visit(page, '/activity');
	await page.getByRole('button', { name: 'More for Oppenheimer' }).click();
	await page.getByRole('menuitem', { name: 'Remove download…' }).click();
	const dialog = page.getByRole('alertdialog');
	await expect(
		dialog.getByRole('switch', { name: 'Also delete the downloaded data' })
	).not.toBeChecked();
	await expect(dialog.getByRole('button', { name: 'Remove download' })).toBeVisible();
	await dialog.getByRole('switch').click();
	await expect(dialog.getByRole('button', { name: 'Remove and delete data' })).toBeVisible();
});

test('the confirm dialog of a finished download is above the sheet', async ({ page }) => {
	await visit(page, '/activity');
	await page.getByRole('button', { name: 'Show all: Downloaded' }).click();
	await page
		.getByRole('dialog')
		.getByRole('button', { name: /^Remove / })
		.first()
		.click();
	const confirm = page.getByRole('alertdialog');
	await confirm.getByRole('button', { name: 'Cancel' }).click();
	await expect(confirm).toBeHidden();
});

test('the request status filters are pressed buttons, not tabs (SH13)', async ({ page }, info) => {
	test.skip(isPhone(info), 'a phone has a select');
	await visit(page, '/requests');
	const filters = page.getByRole('group', { name: 'Request status' });
	await expect(filters.getByRole('tab')).toHaveCount(0);
	await filters.getByRole('button', { name: /^Declined/ }).click();
	await expect(filters.getByRole('button', { pressed: true })).toHaveText(/^Declined/);
});

const RECONNECTING = 'Reconnecting…';

test('the reconnect status keeps its text for screen readers (SH14)', async ({ page }) => {
	await page.routeWebSocket(new RegExp(LIVE_PATH), (socket) => {
		LIVE_OPEN_PACKETS.forEach((packet) => socket.send(packet));
		socket.onMessage(() => socket.close());
	});
	await visit(page, '/');
	await expect(page.getByRole('status').getByText(RECONNECTING)).toBeVisible();
});

for (const path of ['/', '/activity']) {
	test(`every progress bar on ${path} has a name (SH14)`, async ({ page }) => {
		await visit(page, path);
		const bars = await page.getByRole('progressbar').all();
		expect(bars.length).toBeGreaterThan(0);
		for (const bar of bars) await expect(bar).toHaveAccessibleName(/progress/i);
	});
}
