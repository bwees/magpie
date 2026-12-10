const WHEN = new Intl.DateTimeFormat(undefined, {
	month: 'short',
	day: 'numeric',
	hour: 'numeric',
	minute: '2-digit'
});

export function formatWhen(at: string): string {
	return WHEN.format(new Date(at));
}
