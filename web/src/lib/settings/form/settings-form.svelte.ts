import { createContext } from 'svelte';

/** A part of a settings page whose edits wait for the save bar. */
export interface UnsavedSection {
	/** How many settings differ from the saved values. */
	readonly dirtyCount: number;
	/** Stores the edits. Returns false and keeps the edits when the server rejects them. */
	save(): Promise<boolean>;
	/** Puts back the saved values. */
	discard(): void;
}

/** Counts the keys whose values differ. Arrays and objects compare by content. */
export function countChanges<T extends object>(draft: T, saved: T): number {
	const keys = new Set([...Object.keys(draft), ...Object.keys(saved)]) as Set<keyof T>;
	let changed = 0;
	for (const key of keys) {
		if (JSON.stringify(draft[key]) !== JSON.stringify(saved[key])) changed += 1;
	}
	return changed;
}

/**
 * The one save model for Settings: every section on the page adds its edits to one draft. The save bar
 * saves or discards all of them, and a navigation away stops until the admin confirms the loss.
 */
export class SettingsFormManager {
	saving = $state(false);
	/** Where the admin tried to go with unsaved edits. The leave dialog shows while it is set. */
	pendingLeave = $state<string>();
	#sections = $state<UnsavedSection[]>([]);

	get dirtyCount(): number {
		return this.#sections.reduce((total, section) => total + section.dirtyCount, 0);
	}

	get dirty(): boolean {
		return this.dirtyCount > 0;
	}

	/** Adds a section to the draft. Call the result when the section leaves the page. */
	register(section: UnsavedSection): () => void {
		this.#sections = [...this.#sections, section];
		return () => {
			this.#sections = this.#sections.filter((existing) => existing !== section);
		};
	}

	/** Saves each changed section in page order. It stops at the first rejected section. */
	async save(): Promise<boolean> {
		this.saving = true;
		try {
			for (const section of this.#sections) {
				if (section.dirtyCount > 0 && !(await section.save())) return false;
			}
			return true;
		} finally {
			this.saving = false;
		}
	}

	discard(): void {
		for (const section of this.#sections) section.discard();
	}

	/**
	 * Decides on a navigation. Returns true when it must stop: the page has unsaved edits. A navigation
	 * inside the app keeps its target for the leave dialog. Closing the tab gets the browser's own prompt.
	 */
	intercept(target: URL | undefined, unloading: boolean): boolean {
		if (!this.dirty) return false;
		if (!unloading && target) this.pendingLeave = target.pathname + target.search + target.hash;
		return true;
	}

	/** Drops the edits and returns where the admin wanted to go. */
	leave(): string | undefined {
		const target = this.pendingLeave;
		this.discard();
		this.pendingLeave = undefined;
		return target;
	}

	stay(): void {
		this.pendingLeave = undefined;
	}
}

export const [getSettingsForm, setSettingsForm] = createContext<SettingsFormManager>();

/** Adds the section to the page's save bar while the calling component is on the page. */
export function trackUnsaved(section: UnsavedSection): void {
	const form = getSettingsForm();
	$effect(() => form.register(section));
}
