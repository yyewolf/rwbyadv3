import { toasts } from '@rwby/design-core';

// Adapter over the design system's toast store: the notification call sites
// keep their notify* helpers while the rendering is the kit's Toaster.
export type NotificationType = 'success' | 'error' | 'warning' | 'info';

export function notifySuccess(message: string) {
	toasts.add({ title: message, flavor: 'success' });
}

export function notifyError(message: string) {
	toasts.add({ title: message, flavor: 'danger' });
}

export function notifyWarning(message: string) {
	toasts.add({ title: message, flavor: 'info' });
}

export function notifyInfo(message: string) {
	toasts.add({ title: message, flavor: 'info' });
}
