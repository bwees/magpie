import { toast } from 'svelte-sonner';
import { SvelteSet } from 'svelte/reactivity';
import {
	apiErrorMessage,
	createRequest,
	getTitleRequestSeasons,
	type CreateRequestRequest,
	type RequestResponse,
	type SeasonStateResponse,
	type TitleSeasonsResponse
} from '$lib/sdk';
import { seasonLabel } from '$lib/catalog/episodes';
import { MediaKind } from '$lib/catalog/title-page.svelte';
import { LoadStatus } from '$lib/load-status';
import { conflictOf, RequestProblem, RequestScope, RequestStatus } from './requests';

export interface SeasonRequestApi {
	seasons(titleId: string): Promise<TitleSeasonsResponse>;
	create(request: CreateRequestRequest): Promise<RequestResponse>;
}

export const SDK_SEASON_REQUEST_API: SeasonRequestApi = {
	seasons: (titleId) => getTitleRequestSeasons(titleId),
	create: (request) => createRequest(request)
};

export interface SeasonRequestNotifier {
	success: (message: string) => void;
	info: (message: string) => void;
	error: (message: string) => void;
}

export interface RequestableTitle {
	id: string;
	tmdbId: number;
	name: string;
}

const MONITORED_LABEL = 'Monitored';
const REQUESTED_LABEL = 'Requested';

/** The Title page's season request picker: requesters ask for seasons that Magpie does not monitor yet. */
export class SeasonRequest {
	open = $state(false);
	status = $state(LoadStatus.LOADING);
	error = $state('');
	seasons = $state<SeasonStateResponse[]>([]);
	submitting = $state(false);
	readonly chosen = new SvelteSet<number>();

	/** Reads the Title at each use, so a refetch of the page changes nothing here. */
	readonly #title: () => RequestableTitle | undefined;
	readonly #api: SeasonRequestApi;
	readonly #notify: SeasonRequestNotifier;

	constructor(
		title: () => RequestableTitle | undefined,
		api: SeasonRequestApi = SDK_SEASON_REQUEST_API,
		notify: SeasonRequestNotifier = toast
	) {
		this.#title = title;
		this.#api = api;
		this.#notify = notify;
	}

	get canSubmit(): boolean {
		return this.chosen.size > 0 && !this.submitting;
	}

	label(season: SeasonStateResponse): string {
		return seasonLabel(season.number);
	}

	/** Why a season cannot be picked, or an empty string. */
	stateLabel(season: SeasonStateResponse): string {
		if (season.monitored) return MONITORED_LABEL;
		return season.requested ? REQUESTED_LABEL : '';
	}

	isRequestable(season: SeasonStateResponse): boolean {
		return !season.monitored && !season.requested;
	}

	async start(): Promise<void> {
		this.chosen.clear();
		this.open = true;
		await this.load();
	}

	async load(): Promise<void> {
		this.status = LoadStatus.LOADING;
		try {
			this.seasons = (await this.#api.seasons(this.#title().id)).seasons;
			this.status = LoadStatus.READY;
		} catch (error) {
			this.error = apiErrorMessage(error, 'Could not load the seasons.');
			this.status = LoadStatus.ERROR;
		}
	}

	toggle(number: number, on: boolean): void {
		if (on) this.chosen.add(number);
		else this.chosen.delete(number);
	}

	close(): void {
		this.open = false;
	}

	async submit(): Promise<void> {
		if (!this.canSubmit) return;
		this.submitting = true;
		const { name, tmdbId } = this.#title();
		try {
			const created = await this.#api.create({
				kind: MediaKind.SERIES,
				tmdbId,
				scope: RequestScope.SEASONS,
				seasons: [...this.chosen].sort((a, b) => a - b)
			});
			this.#notify.success(
				created.status === RequestStatus.PENDING
					? `Requested more of ${name}. An admin will review it.`
					: `Adding more of ${name}`
			);
			this.open = false;
		} catch (error) {
			switch (conflictOf(error)) {
				case RequestProblem.ALREADY_REQUESTED:
					this.#notify.info('These seasons are already requested');
					this.open = false;
					break;
				case RequestProblem.ALREADY_MONITORED:
					this.#notify.info('These seasons are already monitored');
					this.open = false;
					break;
				default:
					this.#notify.error(apiErrorMessage(error, 'Could not request the seasons.'));
			}
		} finally {
			this.submitting = false;
		}
	}
}
