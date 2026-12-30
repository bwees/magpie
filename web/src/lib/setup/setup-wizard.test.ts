import { beforeEach, describe, expect, it, vi } from 'vitest';
import { HttpError } from '@oazapfts/runtime';
import type {
	ConnectionsResponse,
	HardlinkCheckResponse,
	MeResponse,
	MigrationResponse,
	SetupProgressResponse
} from '$lib/sdk';
import { HealthStatus, Service } from '$lib/connections/services';
import { LinkMode, MediaKind } from '$lib/library/library';
import { MigrationPhase } from '$lib/migration/migration';
import { SetupWizard } from './setup-wizard.svelte';
import { StepOutcome, WIZARD_STEPS, WizardStep } from './steps';

const ADMIN: MeResponse = {
	id: '01JADMIN',
	username: 'admin',
	displayName: 'admin',
	role: 'ADMIN',
	localAdmin: true,
	jellyfin: false,
	onlyOwnTitles: false,
	setupInProgress: true,
	permissions: {
		autoApproveMovies: true,
		autoApproveTv: true,
		reportIssues: true,
		viewOthersRequests: true,
		manageFiles: true
	}
};
const EMPTY_CONNECTIONS: ConnectionsResponse = {
	tmdb: { apiKey: '' },
	qbittorrent: { url: '', apiKey: '', category: 'magpie' },
	prowlarr: { url: '', apiKey: '' },
	jellyfin: { url: '', apiKey: '' },
	openSubtitles: { username: '', password: '' },
	health: []
};
const NO_FOLDERS: HardlinkCheckResponse = { downloadPath: '/downloads', rootFolders: [] };
const ONE_FOLDER: HardlinkCheckResponse = {
	downloadPath: '/downloads',
	rootFolders: [
		{
			id: 'r1',
			kind: MediaKind.MOVIE,
			path: '/media/movies',
			link: LinkMode.HARDLINK,
			titleCount: 0,
			reviewCount: 0
		}
	]
};
const PASSWORD = 'twelve chars plus';
const TMDB_KEY = 'tmdb-key';
const REFUSED = 'connection refused';
const UNPROCESSABLE = 422;

function progress(done: WizardStep[], skipped: WizardStep[] = []): SetupProgressResponse {
	return {
		active: true,
		steps: WIZARD_STEPS.map((spec) => ({
			step: spec.step,
			required: spec.required,
			outcome: done.includes(spec.step)
				? StepOutcome.DONE
				: skipped.includes(spec.step)
					? StepOutcome.SKIPPED
					: StepOutcome.PENDING
		}))
	};
}

const sdk = vi.hoisted(() => ({
	setupAdmin: vi.fn(),
	getConnections: vi.fn(),
	updateConnections: vi.fn(),
	probeConnection: vi.fn(),
	getSetupProgress: vi.fn(),
	setSetupStep: vi.fn(),
	finishSetup: vi.fn(),
	getHardlinkCheck: vi.fn()
}));

vi.mock('$lib/sdk', async (importOriginal) => ({
	...(await importOriginal<typeof import('$lib/sdk')>()),
	...sdk
}));

vi.mock('svelte-sonner', () => ({ toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() } }));

let serverDone: WizardStep[];
let serverSkipped: WizardStep[];

async function wizardPastAdmin(): Promise<SetupWizard> {
	const wizard = new SetupWizard();
	wizard.admin.username = 'admin';
	wizard.admin.password = wizard.admin.confirmation = PASSWORD;
	await wizard.createAdmin();
	return wizard;
}

const indexOf = (step: WizardStep) => WIZARD_STEPS.findIndex((spec) => spec.step === step);

function probeResult(status: HealthStatus, error = '') {
	return { service: Service.TMDB, status, version: '', detail: '', error };
}

describe('SetupWizard', () => {
	beforeEach(() => {
		vi.clearAllMocks();
		serverDone = [WizardStep.LOCAL_ADMIN];
		serverSkipped = [];
		sdk.setupAdmin.mockResolvedValue(ADMIN);
		sdk.getConnections.mockResolvedValue(EMPTY_CONNECTIONS);
		sdk.updateConnections.mockResolvedValue({ ...EMPTY_CONNECTIONS, tmdb: { apiKey: '••••••••' } });
		sdk.getHardlinkCheck.mockResolvedValue(NO_FOLDERS);
		sdk.getSetupProgress.mockImplementation(async () => progress(serverDone, serverSkipped));
		sdk.setSetupStep.mockImplementation(async (step: WizardStep, { outcome }) => {
			if (outcome === StepOutcome.DONE) serverDone.push(step);
			else serverSkipped.push(step);
			return progress(serverDone, serverSkipped);
		});
		sdk.finishSetup.mockResolvedValue({ ...progress(serverDone), active: false });
	});

	it('opens only the admin step until the admin exists', () => {
		const wizard = new SetupWizard();
		expect(wizard.current.step).toBe(WizardStep.LOCAL_ADMIN);
		expect(wizard.canVisit(indexOf(WizardStep.TMDB))).toBe(false);
	});

	it('needs a 12-character password that matches its confirmation', () => {
		const wizard = new SetupWizard();
		wizard.admin.username = 'admin';
		wizard.admin.password = wizard.admin.confirmation = 'short';
		expect(wizard.admin.canSubmit).toBe(false);
		wizard.admin.password = PASSWORD;
		expect(wizard.admin.canSubmit).toBe(false);
		wizard.admin.confirmation = PASSWORD;
		expect(wizard.admin.canSubmit).toBe(true);
	});

	it('closes the admin step for good once the admin is created', async () => {
		const wizard = await wizardPastAdmin();
		expect(wizard.outcomes[WizardStep.LOCAL_ADMIN]).toBe(StepOutcome.DONE);
		expect(wizard.current.step).toBe(WizardStep.TMDB);
		expect(wizard.canVisit(indexOf(WizardStep.LOCAL_ADMIN))).toBe(false);
		expect(wizard.canVisit(indexOf(WizardStep.ARR_IMPORT))).toBe(true);
	});

	it('moves past the created admin and shows the error when the progress does not load', async () => {
		sdk.getSetupProgress.mockRejectedValueOnce(new Error(REFUSED));
		const wizard = await wizardPastAdmin();
		expect(wizard.current.step).toBe(WizardStep.TMDB);
		expect(wizard.adminCreated).toBe(true);
		expect(wizard.stepError).not.toBe('');
		expect(sdk.getConnections).toHaveBeenCalled();
	});

	it('resumes at the first open step from the server after a reload', async () => {
		serverDone = [WizardStep.LOCAL_ADMIN, WizardStep.TMDB];
		serverSkipped = [WizardStep.PROWLARR];
		const wizard = new SetupWizard();

		await wizard.resume();

		expect(wizard.outcomes[WizardStep.TMDB]).toBe(StepOutcome.DONE);
		expect(wizard.outcomes[WizardStep.PROWLARR]).toBe(StepOutcome.SKIPPED);
		expect(wizard.current.step).toBe(WizardStep.QBITTORRENT);
		expect(wizard.canVisit(indexOf(WizardStep.LOCAL_ADMIN))).toBe(false);
	});

	it('tests the draft first and keeps a required step open when the test fails', async () => {
		sdk.probeConnection.mockResolvedValueOnce(probeResult(HealthStatus.UNHEALTHY, REFUSED));
		const wizard = await wizardPastAdmin();
		wizard.connections.forms[Service.TMDB].values.apiKey = TMDB_KEY;

		await wizard.complete();

		expect(sdk.updateConnections).not.toHaveBeenCalled();
		expect(sdk.setSetupStep).not.toHaveBeenCalled();
		expect(wizard.current.step).toBe(WizardStep.TMDB);
		expect(wizard.outcomes[WizardStep.TMDB]).toBe(StepOutcome.PENDING);
		expect(wizard.connections.forms[Service.TMDB].lastTest?.error).toBe(REFUSED);
		expect(wizard.canSkip).toBe(false);
	});

	it('saves a passed draft and records the step on the server', async () => {
		sdk.probeConnection.mockResolvedValueOnce(probeResult(HealthStatus.HEALTHY));
		const wizard = await wizardPastAdmin();
		wizard.connections.forms[Service.TMDB].values.apiKey = TMDB_KEY;

		await wizard.complete();

		expect(sdk.updateConnections).toHaveBeenCalledWith({ tmdb: { apiKey: TMDB_KEY } });
		expect(sdk.setSetupStep).toHaveBeenCalledWith(WizardStep.TMDB, { outcome: StepOutcome.DONE });
		expect(wizard.outcomes[WizardStep.TMDB]).toBe(StepOutcome.DONE);
		expect(wizard.current.step).toBe(WizardStep.QBITTORRENT);
	});

	it('shows the server reason when it refuses a step', async () => {
		sdk.probeConnection.mockResolvedValueOnce(probeResult(HealthStatus.HEALTHY));
		sdk.setSetupStep.mockRejectedValueOnce(
			new HttpError(UNPROCESSABLE, { detail: 'the connection check did not pass' }, new Headers())
		);
		const wizard = await wizardPastAdmin();

		await wizard.complete();

		expect(wizard.stepError).toContain('check did not pass');
		expect(wizard.current.step).toBe(WizardStep.TMDB);
	});

	it('skips an optional step on the server and keeps a done step done', async () => {
		const wizard = await wizardPastAdmin();
		wizard.visit(indexOf(WizardStep.PROWLARR));
		expect(wizard.canSkip).toBe(true);

		await wizard.skip();

		expect(sdk.setSetupStep).toHaveBeenCalledWith(WizardStep.PROWLARR, {
			outcome: StepOutcome.SKIPPED
		});
		expect(wizard.outcomes[WizardStep.PROWLARR]).toBe(StepOutcome.SKIPPED);
		expect(wizard.current.step).toBe(WizardStep.JELLYFIN);
	});

	it('goes back one step but never to the admin step', async () => {
		const wizard = await wizardPastAdmin();
		expect(wizard.canGoBack).toBe(false);
		wizard.visit(indexOf(WizardStep.QBITTORRENT));
		wizard.back();
		expect(wizard.current.step).toBe(WizardStep.TMDB);
	});

	it('needs a root folder before the library step is done', async () => {
		const wizard = await wizardPastAdmin();
		wizard.visit(indexOf(WizardStep.LIBRARY_FOLDERS));
		await wizard.folders.load();
		expect(wizard.canComplete).toBe(false);

		sdk.getHardlinkCheck.mockResolvedValue(ONE_FOLDER);
		await wizard.folders.load();
		expect(wizard.canComplete).toBe(true);
		await wizard.complete();
		expect(wizard.outcomes[WizardStep.LIBRARY_FOLDERS]).toBe(StepOutcome.DONE);
	});

	it('keeps Finish disabled while an import job runs', async () => {
		const wizard = await wizardPastAdmin();
		wizard.visit(indexOf(WizardStep.ARR_IMPORT));
		wizard.migration.state = { phase: MigrationPhase.COMMIT_RUNNING } as MigrationResponse;
		expect(wizard.canFinish).toBe(false);

		wizard.migration.state = { phase: MigrationPhase.DONE } as MigrationResponse;
		expect(wizard.canFinish).toBe(true);
	});

	it('finishes on the server after the last step', async () => {
		serverDone.push(WizardStep.TMDB, WizardStep.QBITTORRENT, WizardStep.LIBRARY_FOLDERS);
		const wizard = await wizardPastAdmin();
		wizard.visit(WIZARD_STEPS.length - 1);
		expect(wizard.finished).toBe(false);

		await wizard.finish();

		expect(sdk.finishSetup).toHaveBeenCalled();
		expect(wizard.finished).toBe(true);
	});

	it('names the open required steps and does not finish', async () => {
		const wizard = await wizardPastAdmin();
		wizard.visit(WIZARD_STEPS.length - 1);

		await wizard.finish();

		expect(sdk.finishSetup).not.toHaveBeenCalled();
		expect(wizard.finished).toBe(false);
		expect(wizard.stepError).toContain('TMDB key');
	});
});
