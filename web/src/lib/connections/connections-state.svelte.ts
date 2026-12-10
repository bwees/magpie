import { toast } from 'svelte-sonner';
import type { LiveConnection } from '$lib/live/live-connection';
import { LoadStatus } from '$lib/load-status';
import type { UnsavedSection } from '$lib/settings/form/settings-form.svelte';
import {
	apiErrorMessage,
	getConnections,
	probeConnection,
	updateConnections,
	type ConnectionsResponse,
	type ServiceHealthChanged,
	type ServiceHealthResponse
} from '$lib/sdk';
import {
	HealthStatus,
	SERVICE_HEALTH_CHANGED,
	SERVICE_ORDER,
	SERVICES,
	storedValues,
	testSummary,
	unknownHealth,
	updateFor,
	type FieldValues,
	type Service,
	type ServiceSpec
} from './services';

/** The result of the last Test of the values in the form. */
export interface ConnectionTest {
	passed: boolean;
	status: HealthStatus;
	error: string;
	/** The line under a passed test: detected version, then what the probe found. */
	summary: string;
	testedAt: string;
}

/** One service's editable fields next to what the server has stored. */
export class ConnectionForm {
	readonly spec: ServiceSpec;
	values = $state<FieldValues>({});
	saved = $state<FieldValues>({});
	saving = $state(false);
	testing = $state(false);
	/** Stays until the next test, so a failure stays readable. */
	lastTest = $state<ConnectionTest>();

	constructor(spec: ServiceSpec) {
		this.spec = spec;
	}

	get dirtyCount(): number {
		return this.spec.fields.filter(
			(field) => (this.values[field.key] ?? '') !== (this.saved[field.key] ?? '')
		).length;
	}

	get dirty(): boolean {
		return this.dirtyCount > 0;
	}

	get busy(): boolean {
		return this.saving || this.testing;
	}

	load(values: FieldValues): void {
		this.values = { ...values };
		this.saved = { ...values };
	}

	discard(): void {
		this.values = { ...this.saved };
	}
}

function formsFor(): Record<Service, ConnectionForm> {
	return Object.fromEntries(
		SERVICE_ORDER.map((service) => [service, new ConnectionForm(SERVICES[service])])
	) as Record<Service, ConnectionForm>;
}

function healthFor(): Record<Service, ServiceHealthResponse> {
	return Object.fromEntries(
		SERVICE_ORDER.map((service) => [service, unknownHealth(service)])
	) as Record<Service, ServiceHealthResponse>;
}

/**
 * Every connection's form and health. Saving or testing one service never touches the others' unsaved edits.
 * With a live connection, health badges follow `platform.ServiceHealthChanged`.
 */
export class ConnectionsState implements UnsavedSection {
	status = $state(LoadStatus.LOADING);
	error = $state('');
	readonly forms = formsFor();
	health = $state(healthFor());
	readonly #stopListening: (() => void)[] = [];

	constructor(live?: LiveConnection) {
		if (live) {
			this.#stopListening.push(
				live.on(SERVICE_HEALTH_CHANGED, (message) =>
					this.applyHealthChange(message.data as ServiceHealthChanged)
				),
				live.onReset(() => this.load())
			);
		}
	}

	async load(): Promise<void> {
		this.status = LoadStatus.LOADING;
		try {
			const connections = await getConnections();
			for (const service of SERVICE_ORDER) {
				this.forms[service].load(storedValues(SERVICES[service], connections));
			}
			this.#applyHealth(connections);
			this.status = LoadStatus.READY;
		} catch (error) {
			this.error = apiErrorMessage(error, 'Could not load connections.');
			this.status = LoadStatus.ERROR;
		}
	}

	get dirtyCount(): number {
		return SERVICE_ORDER.reduce((total, service) => total + this.forms[service].dirtyCount, 0);
	}

	/** Stores every service with edits. It stops at the first service that the server rejects. */
	async save(): Promise<boolean> {
		for (const service of SERVICE_ORDER) {
			if (this.forms[service].dirty && !(await this.saveService(service))) return false;
		}
		return true;
	}

	discard(): void {
		for (const service of SERVICE_ORDER) this.forms[service].discard();
	}

	/** Stores the service's fields. Returns false and toasts when the server rejects them. */
	async saveService(service: Service): Promise<boolean> {
		const form = this.forms[service];
		form.saving = true;
		try {
			const connections = await updateConnections(updateFor(form.spec, form.values));
			form.load(storedValues(form.spec, connections));
			this.#applyHealth(connections);
			return true;
		} catch (error) {
			toast.error(`${form.spec.label} not saved`, { description: apiErrorMessage(error) });
			return false;
		} finally {
			form.saving = false;
		}
	}

	/**
	 * Probes the values in the form and saves nothing. A pass shows a toast. A failure stays on the
	 * form as lastTest. A probe of the stored values also updates the health badge.
	 */
	async test(service: Service): Promise<ConnectionTest> {
		const form = this.forms[service];
		const probedStored = !form.dirty;
		form.testing = true;
		try {
			const result = await probeConnection(form.spec.path, updateFor(form.spec, form.values));
			if (probedStored) this.health[service] = result;
			form.lastTest = testOf(result);
		} catch (error) {
			form.lastTest = failedTest(apiErrorMessage(error));
		} finally {
			form.testing = false;
		}
		if (form.lastTest.passed) {
			toast.success(`${form.spec.label} connected`, { description: form.lastTest.summary });
		}
		return form.lastTest;
	}

	applyHealthChange(change: ServiceHealthChanged): void {
		const service = change.service as Service;
		const current = this.health[service];
		if (!current) return;
		this.health[service] = {
			...current,
			status: change.healthy ? HealthStatus.HEALTHY : HealthStatus.UNHEALTHY,
			error: change.error
		};
	}

	destroy(): void {
		for (const stop of this.#stopListening) stop();
	}

	#applyHealth(connections: ConnectionsResponse): void {
		for (const health of connections.health) {
			this.health[health.service as Service] = health;
		}
	}

}

const NOT_SET_UP = 'Fill in every field first.';

function testOf(result: ServiceHealthResponse): ConnectionTest {
	const status = result.status as HealthStatus;
	if (status === HealthStatus.NOT_CONFIGURED) return failedTest(NOT_SET_UP, status);
	return {
		passed: status === HealthStatus.HEALTHY,
		status,
		error: result.error,
		summary: testSummary(result),
		testedAt: new Date().toISOString()
	};
}

function failedTest(error: string, status = HealthStatus.UNHEALTHY): ConnectionTest {
	return { passed: false, status, error, summary: '', testedAt: new Date().toISOString() };
}
