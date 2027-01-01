# Community hunts

A hunt releases held back teams and gives players a reason to bring others. It is re-runnable from `/admin/hunts/` and needs no one once planned.

## Shape

One open hunt at a time: `scheduled`, `voting`, `hunting`, `finished` or `canceled`. The ballot only takes sets with no card in the boxes (`releases.Held`). There are as many winners as goals; goal i releases the i-th team of the vote. Ties go by ballot order.

Votes are the bot's own, not Discord polls: a poll cannot be counted across servers. One ballot per player, who needs an account.

Wins are not stored. They are the won arenas created between the vote's end and the hunt's end, so a late win of a boss that appeared in time counts. The hunt closes one arena duration after its end.

## Automation

`hunt_tick` runs every minute, takes the hunt's lock and moves it as far as the clock allows. Each step queues unique jobs: `hunt_post` per server, `hunt_rally` for the bosses, `hunt_reward` for the boxes.

Arenas spawn faster during a hunt (`HuntCooldown`, `HuntSpawnChancePct`). The home server gets a boss when the hunt opens and every day at that hour. The finale, an hour before the end, goes to every server with an announcement channel.

Servers turn hunts off with the `hunts` toggle of `/config`.

## Releases without a deploy

`card_releases` holds the base cards released at run time. Every process reads it at startup and every 30 seconds into `cards.SetReleases`, which `IsLootable` and `ReleasedAt` consult, so the newness boost applies too. The reward waits 2 minutes, so no process opens a box of a team it does not know.

A variant held back by its own entry stays held.

## Reward

One special box of the team for each player with a loot share (2 percent) of an arena won so far. The share keeps idle alts out. The ledger ref `hunt:goal` keeps it to one.
