<script lang="ts">
	import LegalPage from '#lib/site/LegalPage.svelte';
	import { SUPPORT_URL } from '#lib/site.js';
</script>

<LegalPage
	title="Terms of Service"
	description="The rules for playing RWBY Adventures."
	path="/tos/"
	updated="2026-12-29"
>
	<p>
		These terms cover the RWBY Adventures Discord bot, the game that opens inside Discord and this
		website. Together they are called the game. By using the game you accept these terms. If you do
		not accept them, do not use it.
	</p>

	<h2>Who runs the game</h2>
	<p>
		RWBY Adventures is a free project made by Yewolf. You can reach Yewolf on the
		<a href={SUPPORT_URL}>support server</a>.
	</p>

	<h2>An unofficial fan project</h2>
	<p>
		RWBY Adventures is made by a fan. It is not affiliated with, endorsed by or sponsored by VIZ
		Media, which owns RWBY, or by Rooster Teeth, which produced the original series. RWBY, its
		characters and its names belong to VIZ Media, LLC.
	</p>

	<h2>Who can play</h2>
	<p>
		You need a Discord account to play, so you must meet Discord's minimum age for your country and
		follow the <a href="https://discord.com/terms">Discord Terms of Service</a>.
	</p>

	<h2>Fair play</h2>
	<p>When you use the game, do not:</p>
	<ul>
		<li>use bots, scripts or modified clients to play for you</li>
		<li>use extra accounts to send cards or Liens to your main account</li>
		<li>
			take advantage of a bug. Report it with <code>/report</code> or on the support server instead
		</li>
		<li>attack, overload or try to break into the game or its servers</li>
		<li>sell or buy cards, Liens, Dust or accounts for real money</li>
		<li>use the game to harass people or to post illegal content</li>
	</ul>
	<p>
		If you break these rules, Yewolf can remove what you gained from it, or limit, suspend or close
		your access to the game. If you think a decision is wrong, ask for a review on the support
		server.
	</p>

	<h2>Cards, Liens and other items</h2>
	<p>
		The game is free and sells nothing for real money. Cards, boxes, Liens, Dust, badges and
		everything else you collect exist only inside the game. They have no real money value and cannot
		be exchanged for money. You can use them in the game, but you do not own them outside it.
	</p>
	<p>
		Boxes give random cards. Trades, market sales and auctions between players are final once they
		complete.
	</p>

	<h2>What you write</h2>
	<p>
		You are responsible for what you post through the game, such as messages sent with
		<code>/rp</code>. Reports sent with <code>/report</code> are published on GitHub, where anyone can
		read them. Do not put private information in them.
	</p>

	<h2>Changes and shutdown</h2>
	<p>
		The game changes over time. Cards, prices, odds and rewards can be adjusted, and features can be
		added or removed. Progress can be lost or reset. The game can also be paused or shut down for
		good. No compensation is owed for virtual items when any of this happens.
	</p>

	<h2>No warranty</h2>
	<p>
		The game is provided as it is, without any warranty. It can have bugs, go offline or lose data.
		As far as the law allows, Yewolf is not liable for damage or loss that comes from using the
		game. Nothing in these terms takes away rights that the law gives you and that cannot be waived.
	</p>

	<h2>Leaving</h2>
	<p>
		You can stop playing at any time. To have your account deleted, follow the steps in the
		<a href="/privacy/">Privacy Policy</a>, which also explains what the game stores about you.
	</p>

	<h2>Changes to these terms</h2>
	<p>
		These terms can change. The date at the top of this page shows the last change. If you keep
		using the game after a change, the new terms apply to you.
	</p>
</LegalPage>
