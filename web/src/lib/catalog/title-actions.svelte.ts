import type { TitleResponse } from '$lib/sdk';
import { ReportIssue } from '$lib/requests/report-issue.svelte';
import { SeasonRequest } from '$lib/requests/season-request.svelte';
import { AutomaticSearch } from '$lib/search/automatic-search.svelte';
import type { SearchTarget } from '$lib/search/search-target';

type TitleFacts = Pick<TitleResponse, 'id' | 'tmdbId' | 'name'>;

/**
 * The actions the Title page offers from its header and its episode rows: release search, the issue
 * report and the season request. The rows and the header share them, so an issue opened from an
 * episode keeps that episode (LB11).
 */
export class TitleActions {
	readonly automatic = new AutomaticSearch();
	readonly report: ReportIssue;
	readonly seasonRequest: SeasonRequest;
	/** The target of the open interactive search dialog. */
	interactiveTarget = $state.raw<SearchTarget>();
	interactiveOpen = $state(false);

	/** title reads the loaded Title. The page creates the actions before the Title arrives. */
	constructor(id: string, title: () => TitleFacts | undefined) {
		this.report = new ReportIssue(id);
		this.seasonRequest = new SeasonRequest(() => title() ?? { id, tmdbId: 0, name: '' });
	}

	searchInteractively(target: SearchTarget): void {
		this.interactiveTarget = target;
		this.interactiveOpen = true;
	}

	reportIssue(episodeId?: string): void {
		this.report.start(episodeId);
	}
}
