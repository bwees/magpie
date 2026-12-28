import { describe, expect, it } from 'vitest';
import {
	findSettings,
	SectionGroup,
	sectionFor,
	sectionGroups,
	sectionsFor,
	SETTINGS_SECTIONS,
	SettingsSection,
	settingsPath
} from './sections';

const LOCAL_ADMIN = { admin: true, localAdmin: true };
const REQUESTER = { admin: false, localAdmin: false };

const find = (query: string, viewer = LOCAL_ADMIN) =>
	findSettings(query, sectionsFor(viewer)).map((hit) => hit.href);

describe('sectionGroups', () => {
	it('puts the sections under the sidebar headings in heading order and drops empty groups', () => {
		const groups = sectionGroups(SETTINGS_SECTIONS);
		expect(groups.map((entry) => entry.group)).toEqual(Object.values(SectionGroup));
		expect(groups.flatMap((entry) => entry.sections)).toEqual(SETTINGS_SECTIONS);
		expect(sectionGroups(sectionsFor(REQUESTER)).map((entry) => entry.group)).toEqual([
			SectionGroup.YOU
		]);
	});
});

describe('findSettings', () => {
	it('links to the setting on its page', () => {
		expect(find('HIDE other')).toEqual(['/settings/account#only-own-titles']);
		expect(find('not watched for')).toEqual(['/settings/library#storage-suggestions']);
		expect(find("view others' requests")).toContain('/settings/users#user-defaults');
		expect(find('opensubtitles password')).toEqual(['/settings/connections#opensubtitles']);
		expect(find('propers and repacks')).toEqual(['/settings/quality#profiles']);
		expect(find('backlog sweep')).toEqual(['/settings/automatic-search#missing-sweep']);
	});

	it('puts pages before settings and needs every word to match', () => {
		expect(find('jellyfin')).toContain('/settings/connections#jellyfin');
		expect(find('jellyfin sign-in')).toEqual(['/settings/users#allow-jellyfin']);
		expect(find('indexers')[0]).toBe('/settings/indexers');
	});

	it('finds only what the viewer may change', () => {
		expect(find('local admin password')).toEqual(['/settings/account#local-password']);
		expect(find('local admin password', { admin: true, localAdmin: false })).toEqual([]);
		expect(find('qbittorrent', REQUESTER)).toEqual([]);
	});
});

describe('sectionsFor', () => {
	it('gives admins every section and requesters only their own settings', () => {
		expect(sectionsFor(LOCAL_ADMIN)).toEqual(SETTINGS_SECTIONS);
		expect(sectionsFor(REQUESTER).map((spec) => spec.section)).toEqual([
			SettingsSection.ACCOUNT,
			SettingsSection.NOTIFICATIONS
		]);
	});
});

describe('sectionFor', () => {
	it('finds the section a path belongs to', () => {
		expect(sectionFor(settingsPath(SettingsSection.CONNECTIONS))?.section).toBe(
			SettingsSection.CONNECTIONS
		);
		expect(sectionFor('/settings/library/import')?.section).toBe(SettingsSection.LIBRARY);
		expect(sectionFor('/settings')).toBeUndefined();
	});
});
