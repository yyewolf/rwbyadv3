# Comeback post

## Intent

About 880 servers kept the bot while it was offline. Nothing tells them v3 is
out: the bot only reacts to people who already have an account. Tell each of
them once, quietly.

## Rules

- One message per server, ever. No ping, no push notification.
- Only servers joined before 2027-01-01 where nobody has used v3.
- It goes to the Discord system channel. No system channel, or no permission
  there: no post.
- One server at a time, servers with recent chat first. `COMEBACK_PER_DAY` is
  the pace: 50 by default (one every 29 minutes), 500 at most, 0 pauses.
- `COMEBACK_TOTAL` is how many servers may get it overall. 0, the default,
  posts nothing. Raise it in steps; lower it to stop.
- The server is claimed before the send: a crash loses a post, never doubles
  one.

## Reading the result

The job logs `comeback posts` with posted, playing and left. `comeback_guilds`
has the detail, and the message ids if the posts must be deleted.

## Non-goals

- DMs to old players or server owners.
- Reminders.
- Using the 2022 player list to choose servers: the privacy page says it only
  serves the welcome back gift.
