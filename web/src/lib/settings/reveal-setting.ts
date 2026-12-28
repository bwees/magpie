const HIGHLIGHT_MS = 1800;
const HIGHLIGHT = 'color-mix(in oklab, var(--primary) 22%, transparent)';

/** Scrolls to the setting and marks it. It waits for a page that still loads. Returns the stop function. */
export function revealSetting(id: string): (() => void) | undefined {
	if (!id) return;
	const show = () => {
		const target = document.getElementById(id);
		if (!target) return false;
		const row = target.closest('[data-setting]') ?? target;
		row.scrollIntoView({ block: 'start' });
		row.animate({ backgroundColor: [HIGHLIGHT, HIGHLIGHT, 'transparent'] }, HIGHLIGHT_MS);
		return true;
	};
	if (show()) return;
	const observer = new MutationObserver(() => {
		if (show()) observer.disconnect();
	});
	observer.observe(document.body, { childList: true, subtree: true });
	return () => observer.disconnect();
}
