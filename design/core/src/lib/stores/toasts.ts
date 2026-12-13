import { writable } from 'svelte/store';

export type ToastFlavor = 'info' | 'success' | 'danger';

export interface Toast {
  id: number;
  title: string;
  body?: string;
  flavor?: ToastFlavor;
}

export type ToastInput = Omit<Toast, 'id'>;

const AUTO_DISMISS_MS = 5000;

let nextId = 1;

const autoDismissTimers = new Map<number, ReturnType<typeof setTimeout>>();

const { subscribe, update } = writable<Toast[]>([]);

function add(toast: ToastInput): void {
  const id = nextId++;
  update((toasts) => [...toasts, { ...toast, id }]);
  autoDismissTimers.set(
    id,
    setTimeout(() => dismiss(id), AUTO_DISMISS_MS),
  );
}

function dismiss(id: number): void {
  const timer = autoDismissTimers.get(id);
  if (timer !== undefined) {
    clearTimeout(timer);
    autoDismissTimers.delete(id);
  }
  update((toasts) => toasts.filter((toast) => toast.id !== id));
}

export const toasts = { subscribe, add, dismiss };
