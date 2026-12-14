import type { AboutResponse } from '$lib/sdk';

const LOCALE = 'en-US';

/** "Version 0.12.0", "Built Dec 1, 2026". The build date is left out when the build did not record it. */
export function aboutFacts(about: AboutResponse, timeZone?: string): string[] {
	const facts = [`Version ${about.version}`];
	if (about.buildDate) {
		const built = new Intl.DateTimeFormat(LOCALE, { dateStyle: 'medium', timeZone });
		facts.push(`Built ${built.format(new Date(about.buildDate))}`);
	}
	return facts;
}
