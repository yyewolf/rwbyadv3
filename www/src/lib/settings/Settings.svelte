<script lang="ts">
	import { onMount } from 'svelte';
	import { Button } from '@rwby/design-core';
	import { getSettings, setGuildChannel, setGuildToggle, setPlayerToggle } from './api';
	import { saveChannel, saveToggle } from './state';
	import type { Settings, Toggle } from './api';

	type Props = { instance: string; onLeave: () => void };
	let { instance, onLeave }: Props = $props();

	let settings = $state<Settings | null>(null);
	// Why the screen could not load, shown instead of the sections.
	let error = $state<string | null>(null);
	// Why the last save failed, shown under the sections until the next one.
	let saveError = $state<string | null>(null);

	onMount(load);

	async function load(): Promise<void> {
		const res = await getSettings(instance);
		if (res.ok) settings = res.data;
		else error = res.error;
	}

	/** The server's sentence, or null when the save went through. */
	async function save(p: Promise<{ ok: boolean; error?: string }>): Promise<string | null> {
		const res = await p;
		return res.ok ? null : (res.error ?? 'Something went wrong. Try again.');
	}

	async function togglePlayer(t: Toggle): Promise<void> {
		if (!settings) return;
		saveError = await saveToggle(settings, 'player', t.key, !t.enabled, () =>
			save(setPlayerToggle(t.key, !t.enabled))
		);
	}

	async function toggleGuild(t: Toggle): Promise<void> {
		if (!settings) return;
		saveError = await saveToggle(settings, 'guild', t.key, !t.enabled, () =>
			save(setGuildToggle(instance, t.key, !t.enabled))
		);
	}

	async function changeChannel(e: Event): Promise<void> {
		if (!settings) return;
		const channelId = (e.currentTarget as HTMLSelectElement).value;
		saveError = await saveChannel(settings, channelId, () =>
			save(setGuildChannel(instance, channelId))
		);
	}
</script>

<div class="settings">
	<header>
		<h2>Settings</h2>
		<Button variant="ghost" size="sm" onclick={onLeave}>Back</Button>
	</header>
	{#if error}
		<p class="empty">{error}</p>
	{:else if !settings}
		<p class="empty">Loading…</p>
	{:else}
		<section>
			<h3>You</h3>
			{#each settings.player.toggles as t (t.key)}
				<label class="row">
					<span>{t.label}</span>
					<input
						type="checkbox"
						role="switch"
						class="switch"
						checked={t.enabled}
						onchange={() => togglePlayer(t)}
					/>
				</label>
			{/each}
		</section>
		{#if settings.guild}
			<section>
				<h3>This server</h3>
				{#if settings.guild.canManage}
					<label class="row channel">
						<span>Announcements channel</span>
						<select value={settings.guild.channelId} onchange={changeChannel}>
							<option value="" disabled={settings.guild.channelId !== ''}>No channel</option>
							{#each settings.guild.channels as c (c.id)}
								<option value={c.id}>{c.name}</option>
							{/each}
						</select>
					</label>
					{#each settings.guild.toggles as t (t.key)}
						<label class="row">
							<span>{t.label}</span>
							<input
								type="checkbox"
								role="switch"
								class="switch"
								checked={t.enabled}
								onchange={() => toggleGuild(t)}
							/>
						</label>
					{/each}
				{:else}
					<p class="note">Only members with Manage Server can change this server's settings.</p>
				{/if}
			</section>
		{/if}
		{#if saveError}
			<p class="saveerror" role="alert">{saveError}</p>
		{/if}
	{/if}
</div>

<style>
	.settings {
		width: min(420px, 100%);
		align-self: stretch;
		justify-self: center;
		display: flex;
		flex-direction: column;
		gap: 10px;
		justify-content: safe center;
		min-height: 0;
		overflow-y: auto;
		text-align: left;
	}
	header {
		display: flex;
		align-items: center;
		justify-content: space-between;
	}
	h2 {
		margin: 0;
		font-size: 22px;
		color: var(--ra-ink-hi);
	}
	.empty {
		margin: 24px 0;
		text-align: center;
		color: var(--ra-ink-lo);
	}
	section {
		display: flex;
		flex-direction: column;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 6px 14px 10px;
	}
	h3 {
		margin: 8px 0 2px;
		font-size: 13px;
		font-weight: 600;
		letter-spacing: 1px;
		text-transform: uppercase;
		color: var(--ra-ink-lo);
	}
	.row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		padding: 8px 0;
		cursor: pointer;
	}
	/* Channel names run long: the picker gets its own full-width line. */
	.row.channel {
		flex-direction: column;
		align-items: stretch;
		gap: 6px;
	}
	.row.channel select {
		max-width: none;
	}
	.row span {
		color: var(--ra-ink-hi);
	}
	.note {
		margin: 6px 0 2px;
		color: var(--ra-ink-lo);
		line-height: 1.5;
	}
	.saveerror {
		margin: 0;
		color: var(--ra-danger);
		font-size: 14px;
	}
	/* A real checkbox drawn as a switch: the track lights up when on. */
	.switch {
		appearance: none;
		flex: none;
		width: 42px;
		height: 24px;
		border-radius: 12px;
		background: var(--ra-canvas-4);
		border: 1px solid var(--ra-line);
		position: relative;
		cursor: pointer;
		transition: background 0.15s ease;
	}
	.switch::after {
		content: '';
		position: absolute;
		top: 2px;
		left: 2px;
		width: 18px;
		height: 18px;
		border-radius: 50%;
		background: var(--ra-ink-hi);
		transition: transform 0.15s ease;
	}
	.switch:checked {
		background: var(--ra-torch);
		border-color: var(--ra-torch);
	}
	.switch:checked::after {
		transform: translateX(18px);
		background: var(--ra-canvas-0);
	}
	select {
		font: inherit;
		font-size: 15px;
		color: var(--ra-ink-hi);
		background: var(--ra-canvas-2);
		border: 1px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		padding: 6px 8px;
		max-width: 180px;
		cursor: pointer;
	}
</style>
