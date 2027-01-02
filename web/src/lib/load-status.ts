/** The state of a data block: skeleton, content, or inline error with Retry. */
export enum LoadStatus {
	LOADING = 'LOADING',
	READY = 'READY',
	ERROR = 'ERROR'
}

/** What a loading, error or empty state shows for a block of data. */
export interface BlockView {
	status: LoadStatus;
	error: string;
	empty: boolean;
}
