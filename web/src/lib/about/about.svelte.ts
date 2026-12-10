import {
	apiErrorMessage,
	getAbout,
	getAttribution,
	type AboutResponse,
	type AttributionResponse
} from '$lib/sdk';
import { aboutFacts } from './about';

/** State behind the About page: the version facts and the TMDB attribution. */
export class AboutPage {
	about = $state<AboutResponse>();
	attribution = $state<AttributionResponse>();
	error = $state('');

	get facts(): string[] {
		return this.about ? aboutFacts(this.about) : [];
	}

	async load(): Promise<void> {
		this.error = '';
		try {
			[this.about, this.attribution] = await Promise.all([getAbout(), getAttribution()]);
		} catch (error) {
			this.error = apiErrorMessage(error);
		}
	}
}
