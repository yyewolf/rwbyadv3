import { DiscordSDK } from '@discord/embedded-app-sdk';

import { setBearer } from '../request';

/** The page was opened outside Discord, without a dev login. */
export class OutsideDiscordError extends Error {
	constructor() {
		super('open this Activity from Discord');
		this.name = 'OutsideDiscordError';
	}
}

/** What starting an account answers: the logged-in session, and the
 * veteran welcome-back text when the start claimed a pack. */
export type BeginResult = { session: ActivitySession; welcomeBack: string };

/** An admin suspended the player: nothing opens for them. */
export class SuspendedError extends Error {}

/** The Discord user has never played the bot: there is no player row.
 * begin creates it and logs them in, for the welcome screen's button. */
export class NoPlayerError extends Error {
	constructor(readonly begin: () => Promise<BeginResult>) {
		super('no player for this Discord user yet');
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

	const token = await tokenOrNoPlayer(code);

	const auth = await sdk.commands.authenticate({ access_token: token.accessToken });
	const userId = auth.user?.id;
	if (!userId) {
		throw new Error('the Discord user is missing from the authentication');
	}
	const inDiscord = (session: string): ActivitySession => {
		setBearer(session);
		return {
			session,
			playerId: userId,
			instanceId: sdk.instanceId,
			guildId: sdk.guildId,
			channelId: sdk.channelId,
			sdk
		};
	};

	// No player yet: the SDK handshake is done, the welcome screen begins
	// with the same access token.
	if (token.session === null) {
		throw new NoPlayerError(async () => {
			const res = await activityPost<BeginResponse>('/apis/activity/begin', {
				accessToken: token.accessToken
			});
			return { session: inDiscord(res.session), welcomeBack: res.welcomeBack };
		});
	}
	return inDiscord(token.session);
}

type BeginResponse = { session: string; welcomeBack: string };

/** The token exchange; a Discord user with no player still gets the access
 * token back, with a null session. */
async function tokenOrNoPlayer(
	code: string
): Promise<{ accessToken: string; session: string | null }> {
	const res = await fetch('/apis/activity/token', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ code })
	});
	const data = (await res.json().catch(() => null)) as
		(Partial<TokenResponse> & { error?: string }) | null;
	if (res.status === 404 && data?.error === 'no_player' && data.accessToken) {
		return { accessToken: data.accessToken, session: null };
	}
	if (data?.error === 'suspended') throw new SuspendedError();
	if (!res.ok || !data?.accessToken || !data.session) {
		throw new Error(data?.error ?? `request failed (${res.status})`);
	}
	return { accessToken: data.accessToken, session: data.session };
}

// In dev mode ?guild=<id> plays a guild's arena as if the Activity had been
// opened there (instanceId dev-<id>, which the server maps to <id>); without
// it the dev browser lands in the shared practice instance.
// An unknown id lands on the welcome screen, whose button starts that
// player through the dev-only begin.
async function devLogin(playerId: string, guild: string | null): Promise<ActivitySession> {
	const inDev = (session: string): ActivitySession => {
		setBearer(session);
		return {
			session,
			playerId,
			instanceId: guild ? `dev-${guild}` : 'dev',
			guildId: guild,
			channelId: null,
			sdk: null
		};
	};
	try {
		const { session } = await activityPost<{ session: string }>('/apis/activity/dev-login', {
			playerId
		});
		return inDev(session);
	} catch (e) {
		if (!(e instanceof NoPlayerError)) throw e;
		throw new NoPlayerError(async () => {
			const res = await activityPost<BeginResponse>('/apis/activity/dev-begin', { playerId });
			return { session: inDev(res.session), welcomeBack: res.welcomeBack };
		});
	}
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
			throw new NoPlayerError(() => Promise.reject(new Error('no player')));
		}
		if (data?.error === 'suspended') throw new SuspendedError();
		throw new Error(data?.error ?? `request failed (${res.status})`);
	}
	return data as T;
}
