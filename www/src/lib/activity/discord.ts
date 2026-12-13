import { DiscordSDK } from '@discord/embedded-app-sdk';

import { setBearer } from '../request';

/** The page was opened outside Discord, without a dev login. */
export class OutsideDiscordError extends Error {
	constructor() {
		super('open this Activity from Discord');
		this.name = 'OutsideDiscordError';
	}
}

/** The Discord user has never played the bot: there is no player row. */
export class NoPlayerError extends Error {
	constructor() {
		super('play the bot once first');
		this.name = 'NoPlayerError';
	}
}

/**
 * A logged-in Activity: the web session for API calls, the player it belongs
 * to, where the Activity was opened, and the SDK (null in a dev browser).
 */
export type ActivitySession = {
	session: string;
	playerId: string;
	instanceId: string;
	guildId: string | null;
	channelId: string | null;
	sdk: DiscordSDK | null;
};

type ActivityConfig = {
	clientId: string;
	dev: boolean;
};

type TokenResponse = {
	accessToken: string;
	session: string;
};

/**
 * Log the player in and return the session: the SDK handshake inside Discord,
 * or the dev login from a plain browser in dev mode. Throws
 * OutsideDiscordError or NoPlayerError, or a plain Error for anything else.
 */
export async function connectActivity(): Promise<ActivitySession> {
	const params = new URLSearchParams(window.location.search);

	if (params.has('frame_id')) {
		return connectInDiscord();
	}

	const config = await fetchConfig();
	if (config.dev && params.has('dev')) {
		return devLogin(params.get('dev') ?? '', params.get('guild'));
	}

	throw new OutsideDiscordError();
}

async function connectInDiscord(): Promise<ActivitySession> {
	const config = await fetchConfig();

	const sdk = new DiscordSDK(config.clientId);
	await sdk.ready();

	const { code } = await sdk.commands.authorize({
		client_id: config.clientId,
		response_type: 'code',
		state: '',
		prompt: 'none',
		scope: ['identify']
	});

	const token = await activityPost<TokenResponse>('/apis/activity/token', { code });

	const auth = await sdk.commands.authenticate({ access_token: token.accessToken });
	if (!auth.user?.id) {
		throw new Error('the Discord user is missing from the authentication');
	}
	setBearer(token.session);

	return {
		session: token.session,
		playerId: auth.user.id,
		instanceId: sdk.instanceId,
		guildId: sdk.guildId,
		channelId: sdk.channelId,
		sdk
	};
}

// In dev mode ?guild=<id> plays a guild's arena as if the Activity had been
// opened there (instanceId dev-<id>, which the server maps to <id>); without
// it the dev browser lands in the shared practice instance.
async function devLogin(playerId: string, guild: string | null): Promise<ActivitySession> {
	const { session } = await activityPost<{ session: string }>('/apis/activity/dev-login', {
		playerId
	});
	setBearer(session);

	return {
		session,
		playerId,
		instanceId: guild ? `dev-${guild}` : 'dev',
		guildId: guild,
		channelId: null,
		sdk: null
	};
}

async function fetchConfig(): Promise<ActivityConfig> {
	const res = await fetch('/apis/activity/config');
	if (!res.ok) {
		throw new Error(`activity config failed (${res.status})`);
	}
	return (await res.json()) as ActivityConfig;
}

// The Activity API answers plain JSON and `error` codes, not the site's
// `{meta, data}` envelope, so it has its own poster instead of request.ts.
async function activityPost<T>(url: string, body: unknown): Promise<T> {
	const res = await fetch(url, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});

	const data = (await res.json().catch(() => null)) as { error?: string } | null;
	if (!res.ok) {
		if (data?.error === 'no_player') {
			throw new NoPlayerError();
		}
		throw new Error(data?.error ?? `request failed (${res.status})`);
	}
	return data as T;
}
