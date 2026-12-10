import type { ProjectionUpdated, TimelineEntryResponse } from '$lib/sdk';
import { LiveEventType, Projection, type ActivitySource, type LiveEvents } from './activity-source';
import { PagedFeed } from './paged-feed.svelte';
import { foldSteps, groupRuns, type Run, type StepLine } from './run-log';

export const COLLAPSED_ENTRIES = 4;

/**
 * A title's timeline, newest first, refetched when Activity records something for the title. It groups
 * the steps into runs and shows milestones only until the user asks for every step.
 */
export class TitleTimeline extends PagedFeed<TimelineEntryResponse> {
	readonly titleId: string;
	expanded = $state(false);
	allSteps = $state(false);

	constructor(titleId: string, source: ActivitySource) {
		super((before) => source.timeline(titleId, before));
		this.titleId = titleId;
	}

	/** The runs to show: every step, or milestones only. */
	get runs(): Run<TimelineEntryResponse>[] {
		const entries = this.allSteps ? this.entries : this.entries.filter((e) => e.milestone);
		return groupRuns(entries.map((entry) => ({ ...entry, titleId: this.titleId })));
	}

	get shownRuns(): Run<TimelineEntryResponse>[] {
		return this.expanded ? this.runs : this.runs.slice(0, COLLAPSED_ENTRIES);
	}

	get canExpand(): boolean {
		return !this.expanded && this.runs.length > COLLAPSED_ENTRIES;
	}

	/** Older pages load only once the timeline is expanded. */
	get canLoadMore(): boolean {
		return this.hasMore && (this.expanded || this.runs.length <= COLLAPSED_ENTRIES);
	}

	/** A run's lines: milestones first, then the other steps, each folded and oldest first. */
	lines(run: Run<TimelineEntryResponse>): StepLine[] {
		const lines = foldSteps(run.entries);
		return [...lines.filter((line) => line.milestone), ...lines.filter((line) => !line.milestone)];
	}

	showAllSteps(all: boolean): void {
		this.allSteps = all;
	}

	expand(): void {
		this.expanded = true;
	}

	connect(live: LiveEvents): () => void {
		const unsubscribers = [
			live.on(LiveEventType.PROJECTION_UPDATED, (message) => {
				const update = message.data as ProjectionUpdated;
				if (update.projection === Projection.TIMELINE && update.title === this.titleId) {
					void this.refresh();
				}
			}),
			live.onReset(() => void this.refresh())
		];
		return () => unsubscribers.forEach((unsubscribe) => unsubscribe());
	}
}
