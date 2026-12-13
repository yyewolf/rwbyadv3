import { render } from '@testing-library/svelte';
import { tick } from 'svelte';
import { describe, expect, it } from 'vitest';

import { Input, Skeleton, Tabs, TileGrid } from '../src/lib';
import { bindableProps } from './fixtures/binding.svelte';

const TAB_ITEMS = [
  { id: 'quest', label: 'Quests' },
  { id: 'market', label: 'Market' },
  { id: 'dungeon', label: 'Dungeons' },
];

describe('Tabs', () => {
  it('updates the bound value when a tab is clicked', async () => {
    const props = bindableProps({ items: TAB_ITEMS, value: 'quest' });
    const { container } = render(Tabs, { props });

    const tabs = () => [...container.querySelectorAll('.ra-tab')];
    expect(tabs()[0].getAttribute('aria-selected')).toBe('true');

    tabs()[2].dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await tick();

    expect(props.value).toBe('dungeon');
    expect(tabs()[2].getAttribute('aria-selected')).toBe('true');
    expect(tabs()[0].getAttribute('aria-selected')).toBe('false');
  });

  it('uses a roving tabindex on the selected tab', () => {
    const { container } = render(Tabs, {
      props: { items: TAB_ITEMS, value: 'market' },
    });

    const tabs = [...container.querySelectorAll('.ra-tab')];
    expect(tabs[1].getAttribute('tabindex')).toBe('0');
    expect(tabs[0].getAttribute('tabindex')).toBe('-1');
    expect(tabs[2].getAttribute('tabindex')).toBe('-1');
  });

  it('moves selection to the next tab on ArrowRight and follows focus', async () => {
    const props = bindableProps({ items: TAB_ITEMS, value: 'quest' });
    const { container } = render(Tabs, { props });

    const tabs = [...container.querySelectorAll('.ra-tab')];
    tabs[0].dispatchEvent(
      new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }),
    );
    await tick();

    expect(props.value).toBe('market');
    expect(tabs[1].getAttribute('aria-selected')).toBe('true');
    expect(document.activeElement).toBe(tabs[1]);
  });

  it('selects the first tab on Home and follows focus', async () => {
    const props = bindableProps({ items: TAB_ITEMS, value: 'dungeon' });
    const { container } = render(Tabs, { props });

    const tabs = [...container.querySelectorAll('.ra-tab')];
    tabs[2].dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Home', bubbles: true }),
    );
    await tick();

    expect(props.value).toBe('quest');
    expect(tabs[0].getAttribute('aria-selected')).toBe('true');
    expect(document.activeElement).toBe(tabs[0]);
  });

  it('clamps ArrowLeft on the first tab and ArrowRight on the last tab', async () => {
    const props = bindableProps({ items: TAB_ITEMS, value: 'quest' });
    const { container } = render(Tabs, { props });

    const tabs = [...container.querySelectorAll('.ra-tab')];
    tabs[0].dispatchEvent(
      new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true }),
    );
    await tick();
    expect(props.value).toBe('quest');

    tabs[2].dispatchEvent(
      new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }),
    );
    await tick();
    expect(props.value).toBe('dungeon');
  });

  it('selects the last tab on End', async () => {
    const props = bindableProps({ items: TAB_ITEMS, value: 'quest' });
    const { container } = render(Tabs, { props });

    const tabs = [...container.querySelectorAll('.ra-tab')];
    tabs[0].dispatchEvent(
      new KeyboardEvent('keydown', { key: 'End', bubbles: true }),
    );
    await tick();

    expect(props.value).toBe('dungeon');
    expect(tabs[2].getAttribute('aria-selected')).toBe('true');
    expect(document.activeElement).toBe(tabs[2]);
  });

  it('renders every item label', () => {
    const { getByText } = render(Tabs, {
      props: { items: TAB_ITEMS, value: 'quest' },
    });

    expect(getByText('Quests')).not.toBeNull();
    expect(getByText('Market')).not.toBeNull();
    expect(getByText('Dungeons')).not.toBeNull();
  });

  it('underlines the active tab with the torch token', () => {
    const { container } = render(Tabs, {
      props: { items: TAB_ITEMS, value: 'market' },
    });

    const tabs = [...container.querySelectorAll('.ra-tab')];
    const active = tabs[1];
    const inactive = tabs[0];

    expect(active.getAttribute('style')).toContain(
      'border-bottom-color: var(--ra-torch)',
    );
    expect(inactive.getAttribute('style')).not.toContain('var(--ra-torch)');
  });
});

describe('Input', () => {
  it('reflects the typed value through the two-way binding', async () => {
    const props = bindableProps({ label: 'Hero Name', value: 'Ruby' });
    const { container } = render(Input, { props });

    const input = container.querySelector('.ra-input-field') as HTMLInputElement;
    expect(input.value).toBe('Ruby');

    input.value = 'Ruby Rose';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await tick();

    expect(props.value).toBe('Ruby Rose');
    expect(input.value).toBe('Ruby Rose');
  });

  it('renders the label in the display font', () => {
    const { container } = render(Input, {
      props: { label: 'Hero Name', value: '' },
    });

    const label = container.querySelector('.ra-input-label');
    expect(label).not.toBeNull();
    expect(label!.className).toContain('font-display');
  });

  it('omits the label when none is provided', () => {
    const { container } = render(Input, { props: { value: '' } });

    expect(container.querySelector('.ra-input-label')).toBeNull();
  });

  it('shows the error message in the danger token with the invalid hook class', () => {
    const { container, getByText } = render(Input, {
      props: { label: 'Hero Name', value: '', error: 'Name is taken' },
    });

    const message = getByText('Name is taken');
    expect(message.getAttribute('style')).toContain('color: var(--ra-danger)');

    const input = container.querySelector('.ra-input-field')!;
    expect(input.className).toContain('ra-input-invalid');
  });

  it('carries the line border on the field class when there is no error', () => {
    const { container } = render(Input, {
      props: { label: 'Hero Name', value: '' },
    });

    const input = container.querySelector('.ra-input-field')!;
    expect(input.className).not.toContain('ra-input-invalid');
    expect(container.querySelector('.ra-input-error')).toBeNull();
  });

  it('associates the error message with the input via aria', () => {
    const { container, getByText } = render(Input, {
      props: { label: 'Hero Name', value: '', error: 'Name is taken' },
    });

    const input = container.querySelector('.ra-input-field')!;
    expect(input.getAttribute('aria-invalid')).toBe('true');

    const describedBy = input.getAttribute('aria-describedby');
    expect(describedBy).toBeTruthy();

    const message = getByText('Name is taken');
    expect(message.getAttribute('id')).toBe(describedBy);
  });

  it('omits the error association when there is no error', () => {
    const { container } = render(Input, {
      props: { label: 'Hero Name', value: '' },
    });

    const input = container.querySelector('.ra-input-field')!;
    expect(input.hasAttribute('aria-invalid')).toBe(false);
    expect(input.hasAttribute('aria-describedby')).toBe(false);
  });
});

describe('Skeleton', () => {
  it('defaults to a card-shaped canvas-tinted pulse block', () => {
    const { container } = render(Skeleton);

    expect(container.querySelector('.ra-skeleton-card')).not.toBeNull();
    const block = container.querySelector('.ra-skeleton-piece')!;
    expect(block.className).toContain('animate-pulse');
    expect(block.getAttribute('style')).toContain(
      'background-color: var(--ra-canvas-3)',
    );
  });

  it('renders the text variant as rounded pulse lines', () => {
    const { container } = render(Skeleton, { props: { variant: 'text' } });

    expect(container.querySelector('.ra-skeleton-text')).not.toBeNull();
    const blocks = container.querySelectorAll('.ra-skeleton-piece');
    expect(blocks).toHaveLength(3);
    expect(blocks[0].className).toContain('rounded-full');
  });

  it('renders the block variant as a single rounded pulse block', () => {
    const { container } = render(Skeleton, { props: { variant: 'block' } });

    expect(container.querySelector('.ra-skeleton-piece')).not.toBeNull();
    expect(container.querySelectorAll('.ra-skeleton-piece')).toHaveLength(1);
  });
});

describe('TileGrid', () => {
  const TILES = ['ruby.png', 'weiss.png', 'blake.png', null, 'yang.png', null];

  it('renders cols × rows cells for a 3×2 grid', () => {
    const { container } = render(TileGrid, { props: { cols: 3, rows: 2 } });

    expect(container.querySelectorAll('.ra-tilegrid-cell')).toHaveLength(6);
  });

  it('uses a repeat(3, 1fr) column template', () => {
    const { container } = render(TileGrid, { props: { cols: 3, rows: 2 } });

    const style = container.querySelector('.ra-tilegrid')!.getAttribute('style') ?? '';
    expect(style).toContain('grid-template-columns: repeat(3, 1fr)');
  });

  it('fills provided tiles with icon images', () => {
    const { container } = render(TileGrid, {
      props: { cols: 3, rows: 2, tiles: TILES },
    });

    const cells = [...container.querySelectorAll('.ra-tilegrid-cell')];
    expect(cells[0].querySelector('img')!.getAttribute('src')).toBe('ruby.png');
    expect(cells[4].querySelector('img')!.getAttribute('src')).toBe('yang.png');
  });

  it('renders missing tiles as void cells with the canvas-0 fill', () => {
    const { container } = render(TileGrid, {
      props: { cols: 3, rows: 2, tiles: TILES },
    });

    const cells = [...container.querySelectorAll('.ra-tilegrid-cell')];
    expect(cells[3].querySelector('img')).toBeNull();
    expect(cells[3].getAttribute('style')).toContain(
      'background-color: var(--ra-canvas-0)',
    );
  });

  it('lays explored tiles as parchment on the dungeon purple', () => {
    const { container } = render(TileGrid, {
      props: { cols: 3, rows: 2, tiles: TILES },
    });

    const cells = [...container.querySelectorAll('.ra-tilegrid-cell')];
    expect(cells[0].getAttribute('style')).toContain(
      'background-color: var(--ra-parchment)',
    );
    expect(container.querySelector('.ra-tilegrid')!.getAttribute('style')).toContain(
      'background-color: var(--ra-canvas-4)',
    );
  });

  it('marks the current cell with the torch ring and aria-current', () => {
    const { container } = render(TileGrid, {
      props: { cols: 3, rows: 2, tiles: TILES, current: 1 },
    });

    const cells = [...container.querySelectorAll('.ra-tilegrid-cell')];
    expect(cells[1].getAttribute('aria-current')).toBe('location');
    expect(cells[1].getAttribute('style')).toContain('outline: 2px solid var(--ra-torch)');
    expect(cells[0].hasAttribute('aria-current')).toBe(false);
  });

  it('treats every cell as void when tiles are omitted', () => {
    const { container } = render(TileGrid, { props: { cols: 2, rows: 2 } });

    const cells = [...container.querySelectorAll('.ra-tilegrid-cell')];
    expect(cells).toHaveLength(4);
    expect(cells.every((cell) => cell.querySelector('img') === null)).toBe(true);
  });
});
