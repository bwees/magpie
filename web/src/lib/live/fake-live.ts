import type { LiveEvents as Payloads } from '$lib/sdk';
import type { LiveEvents } from '$lib/activity/activity-source';
import type { LiveEventName, LiveHandler, ResetListener } from './live-connection';

/** An in-memory live socket for manager tests: emit hands a message to the handlers of its type. */
export class FakeLive implements LiveEvents {
	readonly handlers = new Map<string, Set<LiveHandler<never>>>();
	readonly resets = new Set<ResetListener>();
	/** The title of each followed search. */
	readonly searches = new Map<string, string>();

	on<Name extends LiveEventName>(type: Name, handler: LiveHandler<Name>): () => void {
		const handlers = this.handlers.get(type) ?? new Set();
		handlers.add(handler);
		this.handlers.set(type, handlers);
		return () => handlers.delete(handler);
	}

	onReset(listener: ResetListener): () => void {
		this.resets.add(listener);
		return () => this.resets.delete(listener);
	}

	async subscribe(search: string, title: string): Promise<void> {
		this.searches.set(search, title);
	}

	unsubscribe(search: string): void {
		this.searches.delete(search);
	}

	emit<Name extends LiveEventName>(type: Name, data: Partial<Payloads[Name]> = {}): void {
		this.handlers.get(type)?.forEach((handler) => handler({ data } as never));
	}

	reset(): void {
		this.resets.forEach((listener) => listener());
	}

	get listeners(): number {
		return [...this.handlers.values()].reduce((sum, set) => sum + set.size, 0) + this.resets.size;
	}
}

/** Lets pending promise callbacks run. */
export function settle(): Promise<void> {
	return new Promise((resolve) => setTimeout(resolve, 0));
}
