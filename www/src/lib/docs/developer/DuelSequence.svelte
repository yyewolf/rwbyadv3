<!-- Docs diagram: Every write runs in one transaction that locks the duel row first. Side effects wait for the commit. Colors come from .ra-diagram in app.css. -->
<figure class="ra-diagram">
	<svg viewBox="0 0 1000 640" role="img" aria-label="A duel from challenge to a resolved turn">
		<defs>
			<marker
				id="duelsequence-a"
				viewBox="0 0 10 10"
				refX="9"
				refY="5"
				markerWidth="7"
				markerHeight="7"
				orient="auto-start-reverse"
			>
				<path class="arrowhead" d="M0,0L10,5L0,10z" />
			</marker>
			<marker
				id="duelsequence-aa"
				viewBox="0 0 10 10"
				refX="9"
				refY="5"
				markerWidth="7"
				markerHeight="7"
				orient="auto-start-reverse"
			>
				<path class="arrowhead-accent" d="M0,0L10,5L0,10z" />
			</marker>
		</defs>
		<rect class="box" x="10" y="10" width="140" height="40" rx="6" /><text
			class="title"
			x="80"
			y="35"
			text-anchor="middle"
		>
			Challenger
		</text>
		<line class="lifeline" x1="80" y1="50" x2="80" y2="630" />
		<rect class="box" x="170" y="10" width="140" height="40" rx="6" /><text
			class="title"
			x="240"
			y="35"
			text-anchor="middle"
		>
			Opponent
		</text>
		<line class="lifeline" x1="240" y1="50" x2="240" y2="630" />
		<rect class="box" x="330" y="10" width="150" height="40" rx="6" /><text
			class="title"
			x="405"
			y="35"
			text-anchor="middle"
		>
			commands / live
		</text>
		<line class="lifeline" x1="405" y1="50" x2="405" y2="630" />
		<rect class="box-link" x="500" y="10" width="150" height="40" rx="6" /><text
			class="title"
			x="575"
			y="35"
			text-anchor="middle"
		>
			duels.Engine
		</text>
		<line class="lifeline" x1="575" y1="50" x2="575" y2="630" />
		<rect class="box-danger" x="670" y="10" width="140" height="40" rx="6" /><text
			class="title"
			x="740"
			y="35"
			text-anchor="middle"
		>
			duel.Fight
		</text>
		<line class="lifeline" x1="740" y1="50" x2="740" y2="630" />
		<rect class="box-success" x="835" y="10" width="150" height="40" rx="6" /><text
			class="title"
			x="910"
			y="35"
			text-anchor="middle"
		>
			Postgres · River
		</text>
		<line class="lifeline" x1="910" y1="50" x2="910" y2="630" />
		<path marker-end="url(#duelsequence-a)" class="edge" d="M80 80 L405 80" />
		<text class="label" x="90" y="74" text-anchor="start">/duel challenge @opponent</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M405 100 L575 100" />
		<text class="label" x="415" y="94" text-anchor="start">CreateChallenge</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M575 120 L910 120" />
		<text class="label" x="585" y="114" text-anchor="start">INSERT status=pending</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M405 142 L910 142" />
		<text class="label" x="415" y="136" text-anchor="start">
			post Accept/Decline message, SetMessage, ScheduleExpire(+5m)
		</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M240 182 L405 182" />
		<text class="label" x="250" y="176" text-anchor="start">Accept button</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M405 200 L575 200" />
		<text class="label" x="415" y="194" text-anchor="start">Accept</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M575 220 L910 220" />
		<text class="label" x="585" y="214" text-anchor="start">
			lock row, snapshot both cards, NewSeed()
		</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M575 240 L910 240" />
		<text class="label" x="585" y="234" text-anchor="start">
			status=active, deadline +2m, turn 1 job
		</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M575 260 L405 260" />
		<text class="label" x="415" y="254" text-anchor="start">redraw: fight embed + Join duel</text>
		<rect class="band" x="10" y="276" width="980" height="24" rx="4" />
		<text class="label" x="20" y="293" text-anchor="start">
			both players open the Activity; the live hub polls the row every second
		</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M80 322 L405 322" />
		<text class="label" x="90" y="316" text-anchor="start">pick scythe_sweep (websocket)</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M405 340 L575 340" />
		<text class="label" x="415" y="334" text-anchor="start">Pick</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M575 360 L740 360" />
		<text class="label" x="585" y="354" text-anchor="start">cache.Get, Legal?</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M575 380 L910 380" />
		<text class="label" x="585" y="374" text-anchor="start">pending_a = scythe_sweep</text>
		<text class="label" x="415" y="402" text-anchor="start">
			one side locked: return. The other side only sees locked[0] = true.
		</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M240 432 L405 432" />
		<text class="label" x="250" y="426" text-anchor="start">pick overcharge</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M405 450 L575 450" />
		<text class="label" x="415" y="444" text-anchor="start">Pick</text>
		<path marker-end="url(#duelsequence-aa)" class="edge-accent" d="M575 470 L740 470" />
		<text class="label-accent" x="585" y="464" text-anchor="start">
			Resolve(a, b) returns []Event
		</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M740 492 L575 492" />
		<text class="label" x="585" y="486" text-anchor="start">events, Result()</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M575 520 L910 520" />
		<text class="label" x="585" y="514" text-anchor="start">
			append choices, clear pending, deadline +30s
		</text>
		<text class="label" x="585" y="540" text-anchor="start">
			if over: Finish + grantRewardsTx, same transaction
		</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M575 562 L405 562" />
		<text class="label" x="415" y="556" text-anchor="start">
			after commit: edit message, level-up DMs
		</text>
		<path marker-end="url(#duelsequence-a)" class="edge" d="M575 586 L910 586" />
		<text class="label" x="585" y="580" text-anchor="start">ScheduleTurn(turn + 1)</text>
		<text class="label" x="20" y="616" text-anchor="start">
			repeat until knockout, turn cap, forfeit or two missed deadlines
		</text>
	</svg>
	<figcaption>
		Every write runs in one transaction that locks the duel row first. Side effects wait for the
		commit.
	</figcaption>
</figure>
