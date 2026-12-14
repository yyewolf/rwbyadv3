// A badge the server reports as newly earned, on the box and trade summary
// screens (web/views/badge.go).

export type BadgeView = {
	id: string;
	name: string;
	emoji: string;
};

/** The line a screen shows for one newly earned badge. */
export function newBadgeLine(badge: BadgeView): string {
	return `🏅 New badge: ${badge.emoji} ${badge.name}`;
}
