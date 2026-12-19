// The live fight feed: the arena socket in mode=duel or mode=grimm.

import { ArenaNet } from '../arena/net';
import type { ActivitySession } from '../activity/discord';
import type { DuelFeed, DuelMessage, FightKind } from './types';

/** A feed over the fight hub: a fighter without duelId, a spectator with one. */
export function netFeed(
	session: ActivitySession,
	opts: { mode: FightKind; duelId?: string }
): DuelFeed {
	let net: ArenaNet<DuelMessage> | null = null;
	return {
		subscribe(on) {
			const params: Record<string, string> = { mode: opts.mode };
			if (opts.duelId) params.duel = opts.duelId;
			net = new ArenaNet<DuelMessage>({
				session: session.session,
				params,
				onMessage: (m) => {
					if (m.t === 'welcome') net?.connected();
					on(m);
				},
				onClose: (r) => {
					switch (r.kind) {
						case 'duelOver':
						case 'noDuel':
						case 'replaced':
						case 'retry':
							on({ t: 'closed', why: r.kind });
							break;
						case 'stopped':
							break;
						default:
							on({ t: 'closed', why: 'other' });
					}
				}
			});
			return () => {
				net?.stop();
				net = null;
			};
		},
		pick(c) {
			net?.send({ t: 'pick', c });
		},
		flee() {
			net?.send({ t: 'flee' });
		}
	};
}
