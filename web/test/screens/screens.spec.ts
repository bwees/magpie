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
	W1_REQUEST_SEASONS,
	W5_DECLINE_REASON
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

/** The menus that hold Interactive search: the movie header's, and a season or episode row's. */
const MOVIE_RELEASE_MENU = 'Release search';
const SEASON_MENU = 'Actions for Season 1';
const EPISODE_MENU = 'Actions for S02E02';
const INTERACTIVE_SEARCH = 'Interactive search';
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

/** The speed graphs draw from their second sample on; the fake speeds are steady, so later samples look the same. */
async function waitForSpeedGraphs(page: Page): Promise<void> {
	await expect(page.locator('[data-slot=sparkline] polyline')).toHaveCount(2, { timeout: 5_000 });
}

async function openBell(page: Page): Promise<void> {
	await page.getByRole('button', { name: /^Notifications/ }).click();
	const bell = page.locator('[data-slot=popover-content]');
	await expect(bell.locator('[data-slot=resolved-chip]')).toBeVisible();
	await settleAnimations(bell);
}

const PROBLEM_MENU = 'More for basement-gpu';

async function openProblemMenu(page: Page): Promise<void> {
	await waitForSpeedGraphs(page);
	await page.getByRole('button', { name: PROBLEM_MENU }).click();
	const menu = page.getByRole('menu');
	await expect(menu).toBeVisible();
	await settleAnimations(menu);
}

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

/** W5: opens the form of the destination whose last send failed. */
async function openDestination(page: Page): Promise<void> {
	await page.getByRole('button', { name: 'Edit Discord' }).click();
	await expect(page.getByRole('button', { name: 'Send test' })).toBeVisible();
}

const SCREENS: Screen[] = [
	{ name: 'home', path: '/' },
	{ name: 'movie-title', path: `/titles/${MOVIE_ID}` },
	{ name: 'series-title', path: `/titles/${SERIES_ID}` },
	{ name: 'movies', path: '/movies' },
	{ name: 'tv', path: '/tv' },
	{ name: 'requests', path: '/requests' },
	{ name: 'storage', path: '/storage' },
	{ name: 'requests-issues', path: '/requests?tab=issues' },
	{ name: 'issue-thread', path: '/requests?issue=I1', viewportOnly: true },
	{ name: 'activity', path: '/activity', open: waitForSpeedGraphs },
	{ name: 'activity-history', path: '/activity/history' },
	{ name: 'agents', path: '/activity/agents' },
	{ name: 'bell', path: '/', open: openBell, viewportOnly: true },
	{ name: 'needs-you-menu', path: '/activity', open: openProblemMenu, viewportOnly: true },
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
		open: (page) => openInteractiveSearch(page, SEASON_MENU),
		viewportOnly: true
	},
	{ name: 'movie-progress', path: `/titles/${W1_OPPENHEIMER_ID}` },
	{ name: 'series-title-requester', path: `/titles/${SERIES_ID}`, requester: true },
	{ name: 'step-details', path: `/titles/${SERIES_ID}`, open: openStepDetails },
	{ name: 'title-settings', path: `/titles/${SERIES_ID}`, open: openTitleSettings },
	{
		name: 'season-request',
		path: `/titles/${SERIES_ID}`,
		requester: true,
		open: openSeasonRequest,
		viewportOnly: true
	},
	{ name: 'title-search', path: '/', open: openTitleSearch, viewportOnly: true },
	{ name: 'requester-home', path: '/', requester: true },
	{ name: 'notification-destinations', path: '/settings/notifications' },
	{
		name: 'notification-destination-edit',
		path: '/settings/notifications',
		open: openDestination
	},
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
		api.signIn(screen.requester ?? false);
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
	await expect(page).toHaveScreenshot('interactive-search-trackers.png');
});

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

test('the phone avatar menu has Storage, Settings and Sign out', async ({ page }, info) => {
	test.skip(!isPhone(info), 'phone layout only');
	await visit(page, '/');
	await page.getByRole('button', { name: /^Account menu/ }).click();
	await expect(page.getByRole('menuitem', { name: 'Storage' })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Settings' })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Sign out' })).toBeVisible();
});

// ---- W3 library, requests and storage ----

test('a tap on a poster status icon shows the stage and the download percent', async ({ page }) => {
	const label = `Downloading ${W3_DOWNLOAD_PERCENT}%`;
	await visit(page, '/movies');
	await page.getByRole('button', { name: label }).tap();
	await expect(page.locator('[data-slot=detail-popover]')).toContainText(label);
});

test('a series poster names its missing episodes', async ({ page }) => {
	await visit(page, '/tv');
	await expect(page.getByRole('button', { name: /episodes? missing/ }).first()).toBeVisible();
});

test('Keep in Storage acts at once and offers Undo', async ({ page }) => {
	await page.route(/\/api\/library\/storage\/keep$/, (route) => route.fulfill({ status: 204 }));
	await visit(page, '/storage');
	await page.getByRole('button', { name: /^Keep The Holdovers/ }).click();
	await expect(page.getByRole('button', { name: 'Undo', exact: true })).toBeVisible();
});

test('approve acts at once and offers Undo', async ({ page }) => {
	await page.route(/\/api\/acquisition\/settings$/, (route) =>
		route.fulfill({ json: { defaultProfileId: 'P1' } })
	);
	await page.route(/\/api\/requests\/[^/]+\/approve$/, (route) => route.fulfill({ json: {} }));
	await visit(page, '/requests');
	await page.getByRole('button', { name: 'Approve', exact: true }).first().click();
	await expect(page.getByRole('button', { name: 'Undo', exact: true })).toBeVisible();
});

// ---- end W3 ----

// --- W1 Title page ---

const REQUESTS_PATH = '/api/requests';
const SEASON_REQUEST_MONITORED = 1;
const SEASON_REQUEST_FREE = 2;
const STEP_NAMES = ['Download', 'Import', 'Subtitles', 'Transcode'];

test('a tap on an episode status icon shows its four steps and the failure reason', async ({
	page
}) => {
	await visit(page, `/titles/${SERIES_ID}`);
	await page.getByRole('button', { name: FAILED_EPISODE_STATUS }).tap();
	const details = page.locator('[data-slot=detail-popover]');
	for (const step of STEP_NAMES) {
		await expect(details.getByText(step, { exact: true })).toBeVisible();
	}
	await expect(details).toContainText('No Spanish subtitle met the score limit.');
	await expect(details.getByText(/Severance\.S02/)).toHaveCount(1);
});

test('an episode row shows its status as an icon with no text label', async ({ page }) => {
	await visit(page, `/titles/${SERIES_ID}`);
	const row = page.getByRole('listitem').filter({ has: page.getByText('Good News About Hell') });
	await expect(row.getByRole('button', { name: FAILED_EPISODE_STATUS })).toBeVisible();
	await expect(row.getByText('Subtitles failed')).toHaveCount(0);
});

test('a phone puts the episode facts and status under the episode title', async ({
	page
}, info) => {
	test.skip(!isPhone(info), 'phone layout only');
	await visit(page, `/titles/${SERIES_ID}`);
	const title = await page.getByText('Good News About Hell').first().boundingBox();
	const icon = await page.getByRole('button', { name: FAILED_EPISODE_STATUS }).boundingBox();
	expect(icon?.y ?? 0).toBeGreaterThan((title?.y ?? 0) + (title?.height ?? 0));
});

test('a requester sees no admin or file controls on a title (LB05)', async ({ page }) => {
	api.signIn(true);
	await visit(page, `/titles/${SERIES_ID}`);
	await expect(page.getByRole('tab', { name: 'Settings' })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Find releases' })).toHaveCount(0);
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

test('an admin does not get the season request picker', async ({ page }) => {
	await visit(page, `/titles/${SERIES_ID}`);
	await expect(page.getByRole('button', { name: 'Request seasons' })).toHaveCount(0);
	await expect(page.getByRole('tab', { name: 'Settings' })).toBeVisible();
});

test('Delete title asks first, and Cancel keeps the title', async ({ page }) => {
	await visit(page, `/titles/${SERIES_ID}`);
	await openTitleSettings(page);
	await page.getByRole('button', { name: 'Delete title…' }).click();
	const confirm = page.getByRole('alertdialog');
	await expect(confirm).toContainText('Delete Severance?');
	await confirm.getByRole('button', { name: 'Cancel' }).click();
	await expect(confirm).toHaveCount(0);
});

// --- End of the W1 block. ---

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
	await expect(page.getByRole('link', { name: 'Back to TV' })).toBeVisible();

	await visit(page, '/activity');
	await page.locator(`a[href="/titles/S3"]:visible`).first().click();
	await expect(page.getByRole('link', { name: 'Back to Activity' })).toHaveAttribute(
		'href',
		'/activity'
	);
});

test('the History page keeps its filter in the link', async ({ page }) => {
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

// ---- W5 Home and Activity ----

const W5_LAST_QUEUED_JOB = 'Severance S01E12';

test('the GPU queue pages on the server and reaches the last queued job (HA06)', async ({
	page
}) => {
	await visit(page, '/activity');
	await page.getByRole('button', { name: /queued/ }).click();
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
	await page
		.getByRole('button', { name: /^Remove Oppenheimer/ })
		.first()
		.click();
	const dialog = page.getByRole('alertdialog');
	await expect(
		dialog.getByRole('switch', { name: 'Also delete the downloaded data' })
	).not.toBeChecked();
	await expect(dialog.getByRole('button', { name: 'Remove download' })).toBeVisible();
	await dialog.getByRole('switch').click();
	await expect(dialog.getByRole('button', { name: 'Remove and delete data' })).toBeVisible();
});

test('requester Home shows the requested season’s stage and why a request was declined', async ({
	page
}) => {
	api.signIn(true);
	await visit(page, '/');
	const requests = page.getByRole('region', { name: 'Your recent requests' });
	const severance = requests.getByRole('listitem').filter({ hasText: 'Severance' });
	await expect(severance.getByText('Downloading', { exact: true })).toBeVisible();
	await expect(requests.getByText(W5_DECLINE_REASON)).toBeVisible();
	await expect(page.getByRole('link', { name: 'See all' })).toHaveAttribute('href', '/requests');
});

// ---- end W5 ----
