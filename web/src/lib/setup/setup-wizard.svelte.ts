import { ConnectionsState } from '$lib/connections/connections-state.svelte';
import { MigrationWizard } from '$lib/migration/migration-wizard.svelte';
import {
	apiErrorMessage,
	finishSetup,
	getSetupProgress,
	setSetupStep,
	setupAdmin,
	type MeResponse,
	type SetupProgressResponse
} from '$lib/sdk';
import { PASSWORD_HINTS, passwordProblem } from '$lib/session/password-form.svelte';
import { RootFoldersManager } from '$lib/settings/library/root-folders-manager.svelte';
import { StepKind, StepOutcome, WIZARD_STEPS, WizardStep, type StepSpec } from './steps';

/** The first wizard step: create the local admin. */
export class AdminForm {
	username = $state('');
	password = $state('');
	confirmation = $state('');
	submitting = $state(false);
	error = $state('');

	get hint(): string | undefined {
		if (this.password === '') return undefined;
		const problem = passwordProblem(this.password, this.confirmation);
		return problem && PASSWORD_HINTS[problem];
	}

	get canSubmit(): boolean {
		return (
			this.username.trim() !== '' &&
			passwordProblem(this.password, this.confirmation) === undefined &&
			!this.submitting
		);
	}
}

function pendingOutcomes(): Record<WizardStep, StepOutcome> {
	return Object.fromEntries(WIZARD_STEPS.map((spec) => [spec.step, StepOutcome.PENDING])) as Record<
		WizardStep,
		StepOutcome
	>;
}

const FIRST_STEP_AFTER_ADMIN = 1;

/**
 * The first-run wizard. The server keeps each step's outcome, so a reload resumes where the admin left
 * off. Until the admin exists only the first step is open. After that the admin step is closed for good
 * and every other step can be done, skipped or revisited in any order. A required step has no Skip.
 */
export class SetupWizard {
	index = $state(0);
	outcomes = $state(pendingOutcomes());
	finished = $state(false);
	/** A step action is in flight. */
	busy = $state(false);
	/** Why the server refused the last step action. */
	stepError = $state('');
	readonly admin = new AdminForm();
	readonly connections = new ConnectionsState();
	readonly folders = new RootFoldersManager();
	readonly migration = new MigrationWizard();

	get current(): StepSpec {
		return WIZARD_STEPS[this.index];
	}

	get isLast(): boolean {
		return this.index === WIZARD_STEPS.length - 1;
	}

	get adminCreated(): boolean {
		return this.outcomes[WizardStep.LOCAL_ADMIN] === StepOutcome.DONE;
	}

	/** The current step's connection failed its last test. */
	get blocked(): boolean {
		const service = this.current.service;
		if (!service) return false;
		const test = this.connections.forms[service].lastTest;
		return test !== undefined && !test.passed;
	}

	get canSkip(): boolean {
		return !this.current.required && !this.busy;
	}

	get canGoBack(): boolean {
		return this.index > FIRST_STEP_AFTER_ADMIN && !this.busy;
	}

	/** The library step needs at least one root folder, because Magpie cannot import without one. */
	get canComplete(): boolean {
		if (this.busy) return false;
		if (this.current.kind === StepKind.LIBRARY_FOLDERS) return this.folders.folders.length > 0;
		return true;
	}

	/** Finish waits for a running import job, so the admin does not leave it half done. */
	get canFinish(): boolean {
		return !this.busy && !this.migration.running;
	}

	/** The required steps that are not done yet, in wizard order. */
	get openRequired(): StepSpec[] {
		return WIZARD_STEPS.filter(
			(spec) => spec.required && this.outcomes[spec.step] !== StepOutcome.DONE
		);
	}

	canVisit(index: number): boolean {
		const spec = WIZARD_STEPS[index];
		if (!spec) return false;
		return spec.kind === StepKind.ACCOUNT ? !this.adminCreated : this.adminCreated;
	}

	visit(index: number): void {
		if (!this.canVisit(index)) return;
		this.index = index;
		this.stepError = '';
	}

	back(): void {
		if (this.canGoBack) this.visit(this.index - 1);
	}

	/** Loads the saved progress and opens the first step that is not done or skipped. */
	async resume(): Promise<void> {
		void this.connections.load();
		try {
			this.#apply(await getSetupProgress());
		} catch (error) {
			this.stepError = apiErrorMessage(error, 'Could not load the setup progress.');
			return;
		}
		const open = WIZARD_STEPS.findIndex((spec) => this.outcomes[spec.step] === StepOutcome.PENDING);
		this.index = open < 0 ? WIZARD_STEPS.length - 1 : open;
	}

	/** Creates the local admin and signs them in. Returns the user for the session. */
	async createAdmin(): Promise<MeResponse | undefined> {
		const form = this.admin;
		form.submitting = true;
		form.error = '';
		try {
			const user = await setupAdmin({ username: form.username.trim(), password: form.password });
			form.password = form.confirmation = '';
			this.outcomes[WizardStep.LOCAL_ADMIN] = StepOutcome.DONE;
			this.#advance();
			await this.resume();
			return user;
		} catch (error) {
			form.error = apiErrorMessage(error);
			return undefined;
		} finally {
			form.submitting = false;
		}
	}

	/**
	 * Does the current step and moves on. A connection step first tests the values in the form. It
	 * saves them only when the test passes, and the server checks the saved values again.
	 */
	async complete(): Promise<void> {
		if (!this.canComplete) return;
		this.busy = true;
		this.stepError = '';
		try {
			const service = this.current.service;
			if (service) {
				const test = await this.connections.test(service);
				if (!test.passed) return;
				if (this.connections.forms[service].dirty) {
					if (!(await this.connections.saveService(service))) return;
				}
			}
			if (await this.#record(StepOutcome.DONE)) this.#advance();
		} finally {
			this.busy = false;
		}
	}

	/** Moves on without doing an optional step. A step done earlier stays done. */
	async skip(): Promise<void> {
		if (!this.canSkip) return;
		this.busy = true;
		this.stepError = '';
		try {
			if (await this.#record(StepOutcome.SKIPPED)) this.#advance();
		} finally {
			this.busy = false;
		}
	}

	/** Ends the wizard. The server refuses while a required step is open. */
	async finish(): Promise<void> {
		if (!this.canFinish) return;
		const open = this.openRequired;
		if (open.length > 0) {
			this.stepError = `Finish needs these steps first: ${open.map((spec) => spec.label).join(', ')}.`;
			return;
		}
		this.busy = true;
		this.stepError = '';
		try {
			this.#apply(await finishSetup());
			this.finished = true;
		} catch (error) {
			this.stepError = apiErrorMessage(error, 'Could not finish the setup.');
		} finally {
			this.busy = false;
		}
	}

	async #record(outcome: StepOutcome): Promise<boolean> {
		try {
			this.#apply(await setSetupStep(this.current.step, { outcome }));
			return true;
		} catch (error) {
			this.stepError = apiErrorMessage(error, 'Could not save this step.');
			return false;
		}
	}

	#apply(progress: SetupProgressResponse): void {
		const outcomes = pendingOutcomes();
		for (const step of progress.steps) {
			if (step.step in outcomes) outcomes[step.step as WizardStep] = step.outcome as StepOutcome;
		}
		this.outcomes = outcomes;
	}

	#advance(): void {
		if (!this.isLast) this.index += 1;
	}
}
