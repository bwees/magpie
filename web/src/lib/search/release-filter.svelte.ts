import type { ReleaseDecision, SearchProfileResponse } from '$lib/sdk';
import { isAccepted } from './interactive-search.svelte';
import { resolutionLabel } from './release-facts';
import { bestFirst } from './release-order';

export const HIDDEN_SEGMENT = 'Hidden';
export const SIZE_BINS = 16;
/** Widens the size scale around a single size, so it has room for bins. */
const SINGLE_SIZE_PADDING = 1;

/** The parts of a search the filter reads. */
export interface ReleaseSource {
	releases: ReleaseDecision[];
	order: string[];
	profile?: SearchProfileResponse;
}

export interface Segment {
	/** A resolution label, or HIDDEN_SEGMENT for rejected releases. */
	key: string;
	count: number;
	meetsCutoff: boolean;
}

function segmentOf(release: ReleaseDecision): string {
	return isAccepted(release) ? resolutionLabel(release) : HIDDEN_SEGMENT;
}

function clamp(value: number, low: number, high: number): number {
	return Math.min(high, Math.max(low, value));
}

/** What the release list shows: one resolution or the rejected releases, within a size range. */
export class ReleaseFilter {
	readonly #source: ReleaseSource;

	segment = $state<string | undefined>();
	/** Undefined means no lower limit. */
	minBytes = $state<number | undefined>();
	/** Undefined means no upper limit. */
	maxBytes = $state<number | undefined>();
	selected = $state<ReleaseDecision | undefined>();

	readonly segments = $derived.by(() => this.#segments());
	readonly bins = $derived.by(() => this.#bins());
	readonly lowBin = $derived(
		this.minBytes === undefined ? 0 : clamp(this.#binEdgeIndex(this.minBytes), 0, SIZE_BINS - 1)
	);
	readonly highBin = $derived(
		this.maxBytes === undefined
			? SIZE_BINS
			: clamp(this.#binEdgeIndex(this.maxBytes), this.lowBin + 1, SIZE_BINS)
	);
	readonly shown = $derived.by(() => this.#shown());
	readonly filtered = $derived(
		this.segment !== undefined || this.minBytes !== undefined || this.maxBytes !== undefined
	);

	readonly #scale = $derived.by(() => this.#logScale());
	readonly #inSegment = $derived.by(() => this.#segmentReleases());

	constructor(source: ReleaseSource) {
		this.#source = source;
	}

	/** The highest ranked accepted release. */
	get best(): string | undefined {
		return this.#source.order[0];
	}

	toggleSegment(key: string): void {
		this.segment = this.segment === key ? undefined : key;
	}

	setLowBin(bin: number): void {
		const index = Math.min(bin, this.highBin - 1);
		this.minBytes = index <= 0 ? undefined : this.#binEdge(index);
	}

	setHighBin(bin: number): void {
		const index = Math.max(bin, this.lowBin + 1);
		this.maxBytes = index >= SIZE_BINS ? undefined : this.#binEdge(index);
	}

	select(release: ReleaseDecision): void {
		this.selected = release;
	}

	deselect(): void {
		this.selected = undefined;
	}

	reset(): void {
		this.segment = undefined;
		this.minBytes = undefined;
		this.maxBytes = undefined;
		this.selected = undefined;
	}

	#segments(): Segment[] {
		const cutoffQualities = (this.#source.profile?.buckets ?? [])
			.filter((b) => b.meetsCutoff)
			.flatMap((b) => b.qualityIds);
		const releases = this.#source.releases;
		const keys = releases.map(segmentOf).filter((key, i, all) => all.indexOf(key) === i);
		const rank = (key: string) =>
			key === HIDDEN_SEGMENT
				? -1
				: (releases.find((r) => segmentOf(r) === key)?.quality.resolution ?? 0);
		return keys
			.toSorted((a, b) => rank(b) - rank(a))
			.map((key) => {
				const members = releases.filter((r) => segmentOf(r) === key);
				return {
					key,
					count: members.length,
					meetsCutoff:
						key !== HIDDEN_SEGMENT && members.some((r) => cutoffQualities.includes(r.quality.id))
				};
			});
	}

	#segmentReleases(): ReleaseDecision[] {
		const releases = this.#source.releases;
		if (this.segment === undefined) return releases.filter(isAccepted);
		return releases.filter((r) => segmentOf(r) === this.segment);
	}

	#shown(): ReleaseDecision[] {
		const inRange = this.#inSegment.filter(
			(r) =>
				(this.minBytes === undefined || r.sizeBytes >= this.minBytes) &&
				(this.maxBytes === undefined || r.sizeBytes <= this.maxBytes)
		);
		const accepted = bestFirst(this.#source.order, inRange.filter(isAccepted));
		return [...accepted, ...inRange.filter((r) => !isAccepted(r))];
	}

	#bins(): number[] {
		const counts = Array.from({ length: SIZE_BINS }, () => 0);
		for (const release of this.#inSegment) {
			counts[clamp(Math.floor(this.#position(release.sizeBytes) * SIZE_BINS), 0, SIZE_BINS - 1)] +=
				1;
		}
		return counts;
	}

	/** The log of the smallest and largest sizes, so small files spread out as much as large ones. */
	#logScale(): { low: number; span: number } {
		const logs = this.#source.releases.map((r) => Math.log(Math.max(r.sizeBytes, 1)));
		if (logs.length === 0) return { low: 0, span: 1 };
		const low = Math.min(...logs);
		const high = Math.max(...logs);
		if (high === low) {
			return { low: low - SINGLE_SIZE_PADDING, span: 2 * SINGLE_SIZE_PADDING };
		}
		return { low, span: high - low };
	}

	/** Where a size falls on the scale, from 0 to 1. */
	#position(bytes: number): number {
		return (Math.log(Math.max(bytes, 1)) - this.#scale.low) / this.#scale.span;
	}

	#binEdge(index: number): number {
		return Math.exp(this.#scale.low + (index / SIZE_BINS) * this.#scale.span);
	}

	#binEdgeIndex(bytes: number): number {
		return Math.round(this.#position(bytes) * SIZE_BINS);
	}
}
