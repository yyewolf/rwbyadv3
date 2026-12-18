// Relative times for the wall and the facts: plain words, running on the
// page's one second tick. `now` comes in so tests can pin the clock.

export function formatRelative(at: string, now: number): string {
	const then = Date.parse(at);
	if (!Number.isFinite(then)) return '';

	const seconds = Math.max(0, Math.round((now - then) / 1000));
	if (seconds < 10) return 'just now';
	if (seconds < 60) return `${seconds}s ago`;

	const minutes = Math.floor(seconds / 60);
	if (minutes < 60) return `${minutes} min ago`;

	const hours = Math.floor(minutes / 60);
	if (hours < 24) return `${hours} h ago`;

	return `${Math.floor(hours / 24)} d ago`;
}
