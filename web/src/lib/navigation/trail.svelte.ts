import type { AfterNavigate } from '@sveltejs/kit';

const pathOf = (url: URL) => url.pathname + url.search;

/** The pages of this visit in the order of the browser history, so Back names the page it goes to. */
export class Trail {
	#pages = $state.raw<string[]>([]);
	#at = $state(0);

	/** The page one step back in the browser history. Undefined when this visit did not open it. */
	get previous(): string | undefined {
		return this.#pages[this.#at - 1];
	}

	record({
		from,
		to,
		type,
		delta = 0
	}: Pick<AfterNavigate, 'from' | 'to' | 'type' | 'delta'>): void {
		if (!to) return;
		const page = pathOf(to.url);
		// The shell starts after the first page of a visit, so its first record is the second page.
		if (from && this.#pages.length === 0) this.#start(pathOf(from.url));
		if (type === 'popstate') {
			this.#at += delta;
			if (this.#pages[this.#at] === undefined) this.#start(page);
			return;
		}
		if (!from) return this.#start(page);
		// A page that changes its own query replaces its history entry.
		const replaces = type === 'goto' && from.url.pathname === to.url.pathname;
		if (!replaces) this.#at += 1;
		this.#pages = [...this.#pages.slice(0, this.#at), page];
	}

	#start(page: string): void {
		this.#pages = [page];
		this.#at = 0;
	}
}
