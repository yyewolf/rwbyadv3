<!--
	Every statement here describes what the code does today. A change to what
	is stored, shared or deleted must change this page too: see
	internal/models, internal/app/cleanup.go, internal/monitor,
	internal/veterans, internal/bugtracker and web/auth.
-->
<script lang="ts">
	import LegalPage from '#lib/site/LegalPage.svelte';
	import { SUPPORT_URL } from '#lib/site.js';
</script>

<LegalPage
	title="Privacy Policy"
	description="What RWBY Adventures stores about you, why, and how to have it deleted."
	path="/privacy/"
	updated="2026-12-28"
>
	<p>
		This policy covers the RWBY Adventures Discord bot, the game that opens inside Discord and this
		website. The game is made by Yewolf, who decides how your data is used. You can reach Yewolf on
		the <a href={SUPPORT_URL}>support server</a>.
	</p>

	<h2>In short</h2>
	<ul>
		<li>The game stores your Discord ID, your username and what you do in the game.</li>
		<li>It does not read or store your chat messages.</li>
		<li>It has no ads and no analytics service, and it does not sell your data.</li>
		<li>Bug reports are public.</li>
		<li>You can ask for a copy of your data or for its deletion on the support server.</li>
	</ul>

	<h2>What is stored about players</h2>
	<ul>
		<li>
			<strong>Your account:</strong> your Discord ID, your Discord username when you started, and the
			date you started.
		</li>
		<li>
			<strong>Your game:</strong> your level, Liens, Dust, cards, boxes, badges, favorites, missions,
			dungeon runs, fights, trades, listings, auctions and bids. Some of these also keep the ID of the
			server, channel or message they happened in.
		</li>
		<li>
			<strong>Your settings:</strong> which direct messages you want from the bot.
		</li>
		<li>
			<strong>Your history:</strong> a dated record of what you gained, spent, opened and exchanged, and
			with which player, plus the list of days you used the game.
		</li>
		<li>
			<strong>Your votes:</strong> when you last voted on Top.gg, your voting streak and what your last
			vote paid.
		</li>
		<li>
			<strong>Your GitHub account number:</strong> only if you verify your star with
			<code>/star</code>, together with the fact that you starred the project and when you got its
			reward.
		</li>
	</ul>
	<p>
		The bot also writes technical logs. They hold the Discord ID of whoever used a command or a
		button, which one it was, and details of errors. If you use a command without having an account,
		your Discord ID is still logged and added to the list of days.
	</p>

	<h2>Chat messages</h2>
	<p>
		Chatting in a server that has the bot can earn XP, drop boxes and start arenas. For this,
		Discord tells the bot who sent a message and in which server and channel. The bot has not asked
		Discord for access to message content. Discord still sends it the text of direct messages to the
		bot and of messages that mention it, and the bot ignores that text.
	</p>
	<p>
		What is stored is the result: the XP, the boxes, and how many messages and drops were rewarded
		that day. The daily counts go back to zero every night. If you have no account, nothing is
		stored about your messages.
	</p>

	<h2>What is stored about servers</h2>
	<p>
		For servers, the game stores the server ID, the announcement channel, which features are on and
		when the last arena started. It also stores when someone first used the bot there, and whether
		and where the bot posted its one message saying the game is back. When someone opens the server
		settings, the bot asks Discord whether that person can manage the server. The answer is not
		stored.
	</p>

	<h2>Players from 2022</h2>
	<p>
		Some people who played the 2022 version of RWBY Adventures are on a list used to give them a
		welcome back gift. For each person it holds a Discord ID, a card set and sometimes a character
		name, taken from the data of the 2022 version.
	</p>
	<p>
		If the gift is not claimed, the entry is deleted one year after it was imported. If it is
		claimed, the card set and the character name are erased. The Discord ID, the import date and the
		claim date stay, so the gift cannot be claimed twice. You can ask to be removed from this list
		even if you do not play.
	</p>

	<h2>Cookies and your browser</h2>
	<p>
		This website sets a cookie named <code>session</code> when you log in with Discord. It keeps you
		logged in for 7 days. A cookie named <code>oauthstate</code> protects the login itself. It goes away
		when you close your browser, or after one year if it was set while verifying a GitHub star. Your browser
		also remembers whether you muted the sound and which tutorials you have seen. None of this is used
		for tracking.
	</p>
	<p>
		Logging in gives the game your Discord ID and username, not your email address or your password.
		Your IP address reaches the server when you connect, as on any website. The game does not save
		it in its database.
	</p>

	<h2>Why your data is used</h2>
	<ul>
		<li>
			<strong>To run the game you asked to play:</strong> your account, your game, your settings,
			your votes and your star. The legal basis is the agreement between you and the game, set out
			in the
			<a href="/tos/">Terms of Service</a>.
		</li>
		<li>
			<strong>To keep the game working and fair:</strong> logs, history and the list of days. Every night
			the game compares the trades and sales of the last 30 days to spot extra accounts that feed a main
			account. Administrators see the result. It does not punish anyone by itself. The legal basis is
			the legitimate interest in a stable and fair game.
		</li>
		<li>
			<strong>To welcome back players from 2022:</strong> the list described above. The legal basis is
			the legitimate interest in rewarding returning players.
		</li>
	</ul>

	<h2>Who can see it</h2>
	<ul>
		<li>
			<strong>Other players and visitors:</strong> your profile and badges, your cards when someone trades
			with you, and the messages the bot posts in servers about your drops, fights and sales. The market
			data on this website includes the Discord IDs of sellers and bidders, and its search finds sellers
			by username. The stats page does not say who pulled a card.
		</li>
		<li>
			<strong>Administrators of the game:</strong> your account, your balances, your cards and your history.
		</li>
		<li>
			<strong>Discord:</strong> the game runs inside Discord, so everything the bot posts and every
			command you use goes through it. See the
			<a href="https://discord.com/privacy">Discord privacy policy</a>.
		</li>
		<li>
			<strong>GitHub:</strong> a report sent with <code>/report</code> becomes a public issue on the
			game's GitHub page. It shows the title and the description you wrote, not who you are. If you
			use <code>/star</code>, GitHub tells the game who you are there, when your account was made
			and whether you starred the project. The game keeps only your account number and the star. See
			the
			<a
				href="https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement"
			>
				GitHub privacy statement
			</a>.
		</li>
		<li>
			<strong>Top.gg:</strong> when you vote, Top.gg sends the game your Discord ID. The game sends
			Top.gg nothing about you. See the <a href="https://top.gg/privacy">Top.gg privacy policy</a>.
		</li>
	</ul>

	<h2>How long it is kept</h2>
	<ul>
		<li>
			Your account, your game and your history stay until you ask for their deletion. Accounts that
			are no longer used are not deleted automatically.
		</li>
		<li>Server settings also stay until someone who manages the server asks for their deletion.</li>
		<li>
			Website and game logins expire after 7 days. Expired ones are deleted every night. Logging out
			of the website deletes that login at once.
		</li>
		<li>
			Direct messages waiting to be sent are deleted one day after they are sent, or seven days
			after the bot gives up on sending them.
		</li>
		<li>
			The database keeps the 10,000 most recent warnings and errors. Older ones are deleted every
			night.
		</li>
		<li>
			Short lived records, such as unfinished logins and the screen a command opens, are deleted
			within two days.
		</li>
		<li>The comparison of trades and sales is replaced every night.</li>
		<li>The list of players from 2022 follows the rules above.</li>
	</ul>

	<h2>Your rights</h2>
	<p>
		Under the GDPR you can ask for a copy of your data, in a form you can take elsewhere. You can
		ask to have it corrected or deleted, ask to limit how it is used, and object to uses based on
		legitimate interest.
	</p>
	<p>
		To do this, ask on the <a href={SUPPORT_URL}>support server</a> with the Discord account the request
		is about. There is no command for it: requests are handled by hand. Do not post private details in
		a public channel. Say that you have a privacy request and ask to continue in private.
	</p>
	<p>
		Deleting your account ends your progress for good. Messages the bot already posted on Discord
		and reports on GitHub are stored there, so mention them if you want them removed too.
	</p>
	<p>
		If you are not happy with the answer, you can complain to the data protection authority of your
		country. The European Data Protection Board has
		<a href="https://www.edpb.europa.eu/about-edpb/our-members_en">a list of them</a>.
	</p>

	<h2>Changes to this policy</h2>
	<p>
		This policy changes when the game changes what it stores. The date at the top of this page shows
		the last change.
	</p>
</LegalPage>
