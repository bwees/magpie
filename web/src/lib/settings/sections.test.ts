import { describe, expect, it } from 'vitest';
import {
	filterSections,
	SectionGroup,
	sectionFor,
	sectionGroups,
	sectionsFor,
	SETTINGS_SECTIONS,
	SettingsSection,
	settingsPath,
	showsSectionNav
} from './sections';

describe('sectionGroups', () => {
	it('puts the sections under the sidebar headings in heading order and drops empty groups', () => {
		const groups = sectionGroups(SETTINGS_SECTIONS);
		expect(groups.map((entry) => entry.group)).toEqual(Object.values(SectionGroup));
		expect(groups.flatMap((entry) => entry.sections)).toHaveLength(SETTINGS_SECTIONS.length);
		expect(sectionGroups(sectionsFor(false)).map((entry) => entry.group)).toEqual([
			SectionGroup.SYSTEM
		]);
	});
});

describe('showsSectionNav', () => {
	it('hides the section list and search when there is only one section', () => {
		expect(showsSectionNav(sectionsFor(true))).toBe(true);
		expect(showsSectionNav(sectionsFor(false))).toBe(false);
	});
});

describe('filterSections', () => {
	it('lists every section for an empty query', () => {
		expect(filterSections('  ')).toEqual(SETTINGS_SECTIONS);
	});

	it('matches names and keywords, ignoring case', () => {
		expect(filterSections('QBITTORRENT').map((s) => s.section)).toEqual([
			SettingsSection.CONNECTIONS
		]);
		expect(filterSections('backups').map((s) => s.section)).toEqual([SettingsSection.GENERAL]);
	});

	it('needs every word to match', () => {
		expect(filterSections('jellyfin roles').map((s) => s.section)).toEqual([SettingsSection.USERS]);
	});
});

describe('sectionsFor', () => {
	it('gives admins every section and requesters only Notifications', () => {
		expect(sectionsFor(true)).toEqual(SETTINGS_SECTIONS);
		expect(sectionsFor(false).map((s) => s.section)).toEqual([SettingsSection.NOTIFICATIONS]);
	});
});

describe('sectionFor', () => {
	it('finds the section a path belongs to', () => {
		expect(sectionFor(settingsPath(SettingsSection.CONNECTIONS))?.section).toBe(
			SettingsSection.CONNECTIONS
		);
		expect(sectionFor('/settings/unknown')).toBeUndefined();
	});
});
