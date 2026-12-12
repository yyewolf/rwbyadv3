import { render } from '@testing-library/svelte';
import { tick } from 'svelte';
import { createRawSnippet } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { Modal, Toaster, toasts } from '../src/lib';
import type { Toast } from '../src/lib';

const children = createRawSnippet(() => ({ render: () => 'Modal body' }));

function getToasts(): Toast[] {
  let snapshot: Toast[] = [];
  const unsubscribe = toasts.subscribe((value) => {
    snapshot = value;
  });
  unsubscribe();
  return snapshot;
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
});

afterEach(() => {
  vi.runOnlyPendingTimers();
  vi.useRealTimers();
});

describe('toasts store', () => {
  it('adds two toasts with ids 1 and 2, and dismiss(1) leaves one', () => {
    toasts.add({ title: 'First' });
    toasts.add({ title: 'Second' });

    expect(getToasts().map((toast) => toast.id)).toEqual([1, 2]);

    toasts.dismiss(1);

    expect(getToasts().map((toast) => toast.id)).toEqual([2]);
  });

  it('keeps the provided title, body and flavor on the entry', () => {
    toasts.add({ title: 'Saved', body: 'Progress written', flavor: 'success' });

    const [toast] = getToasts().slice(-1);

    expect(toast.title).toBe('Saved');
    expect(toast.body).toBe('Progress written');
    expect(toast.flavor).toBe('success');
  });

  it('auto-dismisses a toast five seconds after it was added', () => {
    toasts.add({ title: 'Fleeting' });

    expect(getToasts()).toHaveLength(1);

    vi.advanceTimersByTime(4999);
    expect(getToasts()).toHaveLength(1);

    vi.advanceTimersByTime(1);
    expect(getToasts()).toHaveLength(0);
  });

  it('cancels the auto-dismiss timer when dismissed early', () => {
    toasts.add({ title: 'Cancellable' });
    expect(vi.getTimerCount()).toBe(1);

    const [toast] = getToasts();
    toasts.dismiss(toast.id);

    expect(vi.getTimerCount()).toBe(0);
  });

  it('does not fire a dead id timer after dismissal', () => {
    let notifications = 0;
    const unsubscribe = toasts.subscribe(() => {
      notifications += 1;
    });

    toasts.add({ title: 'Ghost' });
    const [toast] = getToasts();
    toasts.dismiss(toast.id);

    const notificationsAfterDismiss = notifications;
    vi.advanceTimersByTime(5000);

    expect(notifications).toBe(notificationsAfterDismiss);
    unsubscribe();
  });

  it('dismisses unknown ids without throwing', () => {
    expect(() => toasts.dismiss(999)).not.toThrow();
    expect(getToasts()).toHaveLength(0);
  });
});

describe('Toaster', () => {
  it('renders every toast title and body from the store', async () => {
    const { getByText } = render(Toaster);

    toasts.add({ title: 'Boss defeated', body: 'Grimm cleared' });
    toasts.add({ title: 'Quest updated' });
    await tick();

    expect(getByText('Boss defeated')).not.toBeNull();
    expect(getByText('Grimm cleared')).not.toBeNull();
    expect(getByText('Quest updated')).not.toBeNull();
  });

  it('edges info toasts with the rare-blue bright token', async () => {
    const { container } = render(Toaster);

    toasts.add({ title: 'Tip', flavor: 'info' });
    await tick();

    const style = container.querySelector('.ra-toast')!.getAttribute('style') ?? '';
    expect(style).toContain('border-color: var(--ra-rarity-rare-bright)');
  });

  it('edges success toasts with the uncommon-green bright token', async () => {
    const { container } = render(Toaster);

    toasts.add({ title: 'Saved', flavor: 'success' });
    await tick();

    const style = container.querySelector('.ra-toast')!.getAttribute('style') ?? '';
    expect(style).toContain('border-color: var(--ra-rarity-uncommon-bright)');
  });

  it('edges danger toasts with the collector-red bright token', async () => {
    const { container } = render(Toaster);

    toasts.add({ title: 'Failed', flavor: 'danger' });
    await tick();

    const style = container.querySelector('.ra-toast')!.getAttribute('style') ?? '';
    expect(style).toContain('border-color: var(--ra-rarity-collector-bright)');
  });

  it('edges flavorless toasts with the line token', async () => {
    const { container } = render(Toaster);

    toasts.add({ title: 'Note' });
    await tick();

    const style = container.querySelector('.ra-toast')!.getAttribute('style') ?? '';
    expect(style).toContain('border-color: var(--ra-line)');
  });

  it('drops the toast from the DOM after the 5 second auto-dismiss', async () => {
    const { getByText, queryByText } = render(Toaster);

    toasts.add({ title: 'Fleeting' });
    await tick();
    expect(getByText('Fleeting')).not.toBeNull();

    vi.advanceTimersByTime(5000);
    await tick();

    expect(queryByText('Fleeting')).toBeNull();
  });
});

describe('Modal', () => {
  it('renders nothing while closed', () => {
    const { container } = render(Modal, {
      props: { open: false, title: 'Confirm', children },
    });

    expect(container.querySelector('.ra-modal-backdrop')).toBeNull();
    expect(container.textContent).toBe('');
  });

  it('renders the title on a void Panel inside the backdrop while open', () => {
    const { container, getByText } = render(Modal, {
      props: { open: true, title: 'Confirm', children },
    });

    expect(container.querySelector('.ra-modal-backdrop')).not.toBeNull();
    expect(container.querySelector('.ra-panel-void')).not.toBeNull();
    expect(getByText('Confirm')).not.toBeNull();
    expect(container.textContent).toContain('Modal body');
  });

  it('dims the backdrop with canvas-0 at 70% opacity', () => {
    const { container } = render(Modal, {
      props: { open: true, title: 'Confirm', children },
    });

    const style =
      container.querySelector('.ra-modal-backdrop')!.getAttribute('style') ?? '';
    expect(style).toContain('rgb(18 10 28 / 0.7)');
  });

  it('calls onclose when Escape is pressed', () => {
    const onclose = vi.fn();
    render(Modal, {
      props: { open: true, title: 'Confirm', children, onclose },
    });

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));

    expect(onclose).toHaveBeenCalledTimes(1);
  });

  it('ignores keys other than Escape', () => {
    const onclose = vi.fn();
    render(Modal, {
      props: { open: true, title: 'Confirm', children, onclose },
    });

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));

    expect(onclose).not.toHaveBeenCalled();
  });

  it('ignores Escape while closed', () => {
    const onclose = vi.fn();
    render(Modal, {
      props: { open: false, title: 'Confirm', children, onclose },
    });

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));

    expect(onclose).not.toHaveBeenCalled();
  });

  it('calls onclose when the backdrop itself is clicked', () => {
    const onclose = vi.fn();
    const { container } = render(Modal, {
      props: { open: true, title: 'Confirm', children, onclose },
    });

    container
      .querySelector('.ra-modal-backdrop')!
      .dispatchEvent(new MouseEvent('click', { bubbles: true }));

    expect(onclose).toHaveBeenCalledTimes(1);
  });

  it('ignores clicks originating inside the panel', () => {
    const onclose = vi.fn();
    const { container } = render(Modal, {
      props: { open: true, title: 'Confirm', children, onclose },
    });

    container
      .querySelector('.ra-modal')!
      .dispatchEvent(new MouseEvent('click', { bubbles: true }));

    expect(onclose).not.toHaveBeenCalled();
  });

  it('moves focus to the modal panel while open and restores it on close', async () => {
    document.body.focus();
    const trigger = document.createElement('button');
    trigger.textContent = 'Open';
    document.body.appendChild(trigger);
    trigger.focus();
    expect(document.activeElement).toBe(trigger);

    const { rerender, unmount } = render(Modal, {
      props: { open: true, title: 'Confirm', children },
    });
    await tick();

    const dialog = document.querySelector<HTMLElement>('.ra-modal')!;
    expect(dialog.getAttribute('tabindex')).toBe('-1');
    expect(document.activeElement).toBe(dialog);

    rerender({ open: false, title: 'Confirm', children });
    await tick();

    expect(document.activeElement).toBe(trigger);
    trigger.remove();
    unmount();
  });

  it('does not move focus while closed', async () => {
    const trigger = document.createElement('button');
    trigger.textContent = 'Open';
    document.body.appendChild(trigger);
    trigger.focus();

    const { unmount } = render(Modal, {
      props: { open: false, title: 'Confirm', children },
    });
    await tick();

    expect(document.activeElement).toBe(trigger);
    trigger.remove();
    unmount();
  });
});
