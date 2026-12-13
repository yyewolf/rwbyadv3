import { render } from '@testing-library/svelte';
import { tick } from 'svelte';
import { createRawSnippet } from 'svelte';
import { describe, expect, it } from 'vitest';

import { Modal } from '../src/lib';

const children = createRawSnippet(() => ({ render: () => 'Modal body' }));

const fields = createRawSnippet(() => ({
  render: () =>
    '<div><button type="button" data-field="first">First</button><input type="text" data-field="middle" /><button type="button" data-field="last">Last</button></div>',
}));

function openWithFields() {
  return render(Modal, {
    props: { open: true, title: 'Confirm', children: fields },
  });
}

function openModalTabbables(): HTMLElement[] {
  const dialog = document.querySelector<HTMLElement>('.ra-modal')!;
  return [...dialog.querySelectorAll<HTMLElement>('button, input')];
}

function pressTab(shift = false): void {
  window.dispatchEvent(
    new KeyboardEvent('keydown', { key: 'Tab', shiftKey: shift, cancelable: true }),
  );
}

describe('Modal focus trap', () => {
  it('wraps Tab from the last focusable element to the first', async () => {
    openWithFields();
    await tick();
    const [first, , last] = openModalTabbables();
    last.focus();
    expect(document.activeElement).toBe(last);

    pressTab();

    expect(document.activeElement).toBe(first);
  });

  it('wraps Shift+Tab from the first focusable element to the last', async () => {
    openWithFields();
    await tick();
    const [first, , last] = openModalTabbables();
    first.focus();
    expect(document.activeElement).toBe(first);

    pressTab(true);

    expect(document.activeElement).toBe(last);
  });

  it('steps through focusables in order between the wrap points', async () => {
    openWithFields();
    await tick();
    const [first, middle] = openModalTabbables();
    first.focus();

    pressTab();

    expect(document.activeElement).toBe(middle);
  });

  it('moves from the dialog container into the first focusable on Tab', async () => {
    openWithFields();
    await tick();
    const dialog = document.querySelector('.ra-modal')!;
    const [first] = openModalTabbables();
    // Focus-in on open leaves the container itself focused.
    expect(document.activeElement).toBe(dialog);

    pressTab();

    expect(document.activeElement).toBe(first);
  });

  it('enters the cycle from the back on Shift+Tab when focus is outside the modal', async () => {
    openWithFields();
    await tick();
    const [, , last] = openModalTabbables();
    const outside = document.createElement('button');
    document.body.appendChild(outside);
    outside.focus();
    expect(document.activeElement).toBe(outside);

    pressTab(true);

    expect(document.activeElement).toBe(last);
    outside.remove();
  });

  it('keeps the dialog focused when it contains no tabbable elements', async () => {
    render(Modal, { props: { open: true, title: 'Confirm', children } });
    await tick();
    const dialog = document.querySelector('.ra-modal')!;
    expect(document.activeElement).toBe(dialog);

    pressTab();

    expect(document.activeElement).toBe(dialog);
  });

  it('does not trap Tab while the modal is closed', async () => {
    const outside = document.createElement('button');
    document.body.appendChild(outside);
    outside.focus();

    render(Modal, { props: { open: false, title: 'Confirm', children: fields } });
    await tick();

    pressTab();

    expect(document.activeElement).toBe(outside);
    outside.remove();
  });
});
