import { describe, expect, it } from 'vitest';
import { countChanges, SettingsFormManager, type UnsavedSection } from './settings-form.svelte';

const SETTINGS_PATH = '/settings/library';

class FakeSection implements UnsavedSection {
	dirtyCount: number;
	saves = 0;
	discards = 0;
	accept: boolean;

	constructor(dirtyCount: number, accept = true) {
		this.dirtyCount = dirtyCount;
		this.accept = accept;
	}

	async save(): Promise<boolean> {
		this.saves += 1;
		if (this.accept) this.dirtyCount = 0;
		return this.accept;
	}

	discard(): void {
		this.discards += 1;
		this.dirtyCount = 0;
	}
}

describe('SettingsFormManager', () => {
	it('adds the dirty count of every section', () => {
		const form = new SettingsFormManager();
		form.register(new FakeSection(2));
		const remove = form.register(new FakeSection(1));
		expect(form.dirtyCount).toBe(3);
		remove();
		expect(form.dirtyCount).toBe(2);
	});

	it('saves only changed sections and stops at a rejected one', async () => {
		const form = new SettingsFormManager();
		const clean = new FakeSection(0);
		const rejected = new FakeSection(1, false);
		const later = new FakeSection(1);
		form.register(clean);
		form.register(rejected);
		form.register(later);

		expect(await form.save()).toBe(false);
		expect(clean.saves).toBe(0);
		expect(rejected.saves).toBe(1);
		expect(later.saves).toBe(0);
		expect(form.dirtyCount).toBe(2);
	});

	it('discards every section', () => {
		const form = new SettingsFormManager();
		const one = new FakeSection(1);
		const two = new FakeSection(2);
		form.register(one);
		form.register(two);
		form.discard();
		expect(form.dirty).toBe(false);
	});

	it('stops a navigation away from unsaved edits until the admin confirms', () => {
		const form = new SettingsFormManager();
		expect(form.intercept(new URL(`http://magpie${SETTINGS_PATH}`), false)).toBe(false);

		const section = new FakeSection(1);
		form.register(section);
		expect(form.intercept(new URL(`http://magpie${SETTINGS_PATH}`), false)).toBe(true);
		expect(form.pendingLeave).toBe(SETTINGS_PATH);

		form.stay();
		expect(form.pendingLeave).toBeUndefined();
		expect(section.dirtyCount).toBe(1);

		form.intercept(new URL(`http://magpie${SETTINGS_PATH}`), false);
		expect(form.leave()).toBe(SETTINGS_PATH);
		expect(section.discards).toBe(1);
		expect(form.intercept(new URL(`http://magpie${SETTINGS_PATH}`), false)).toBe(false);
	});

	it('stops closing the tab without a target', () => {
		const form = new SettingsFormManager();
		form.register(new FakeSection(1));
		expect(form.intercept(undefined, true)).toBe(true);
		expect(form.pendingLeave).toBeUndefined();
	});
});

describe('countChanges', () => {
	it('counts the keys that differ', () => {
		expect(countChanges({ a: 1, b: [1, 2], c: 'x' }, { a: 1, b: [1, 3], c: 'y' })).toBe(2);
	});
});
