import { SvelteSet } from 'svelte/reactivity';

/** Which seasons of the episode list are open, and which episodes show their files inline. */
export class EpisodeList {
	readonly #seasons = new SvelteSet<number>();
	readonly #episodes = new SvelteSet<string>();
	#started = false;

	/** Opens the first season of the list once, when the seasons first arrive. */
	openNewest(seasonNumbers: number[]): void {
		if (this.#started || seasonNumbers.length === 0) return;
		this.#started = true;
		this.#seasons.add(seasonNumbers[0]);
	}

	isSeasonOpen(number: number): boolean {
		return this.#seasons.has(number);
	}

	toggleSeason(number: number): void {
		if (!this.#seasons.delete(number)) this.#seasons.add(number);
	}

	isEpisodeOpen(id: string): boolean {
		return this.#episodes.has(id);
	}

	toggleEpisode(id: string): void {
		if (!this.#episodes.delete(id)) this.#episodes.add(id);
	}
}
