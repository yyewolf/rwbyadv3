import { createSubscriber } from 'svelte/reactivity';

// One timer for every countdown on the page, running only while one is shown.
const subscribe = createSubscriber((update) => {
	const timer = setInterval(update, 1000);
	return () => clearInterval(timer);
});

/** The current time in ms. Read in markup or a derived, it ticks each second. */
export const clock = {
	get now(): number {
		subscribe();
		return Date.now();
	}
};
