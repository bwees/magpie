/** The state of a data block: skeleton, content, or inline error with Retry. */
export enum LoadStatus {
	LOADING = 'LOADING',
	READY = 'READY',
	ERROR = 'ERROR'
}

/** What a loading, error or empty state shows for a block of data. */
export interface BlockView {
	/** Also takes the activity code's copy of LoadStatus, which has the same values. */
	status: `${LoadStatus}`;
	error: string;
	empty: boolean;
}

/**
 * The results of a list filter: the state of the data that the filter needs, so a filter never shows
 * results or "no match" before that data arrives.
 */
export function filterResults(
	source: Pick<BlockView, 'status' | 'error'>,
	noMatch: boolean
): BlockView {
	return {
		status: source.status,
		error: source.error,
		empty: source.status === LoadStatus.READY && noMatch
	};
}
