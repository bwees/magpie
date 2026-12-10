import { HISTORY_CATEGORIES, HistoryCategory } from './event-kinds';

/** The query parameters of /activity/history, so a filtered view can be linked. */
export enum HistoryParam {
	CATEGORY = 'category',
	SEARCH = 'q'
}

export interface HistoryQuery {
	category: HistoryCategory;
	search: string;
}

export function historyQueryFrom(params: URLSearchParams): HistoryQuery {
	const category = params.get(HistoryParam.CATEGORY) as HistoryCategory | null;
	return {
		category: category && HISTORY_CATEGORIES.includes(category) ? category : HistoryCategory.ALL,
		search: params.get(HistoryParam.SEARCH) ?? ''
	};
}

/** The query string of a view: empty for the whole history. */
export function historySearch(query: HistoryQuery): string {
	const params = new URLSearchParams();
	if (query.category !== HistoryCategory.ALL) params.set(HistoryParam.CATEGORY, query.category);
	if (query.search) params.set(HistoryParam.SEARCH, query.search);
	return params.toString();
}
