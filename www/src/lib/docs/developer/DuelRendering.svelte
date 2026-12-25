<!-- Docs diagram: The same events feed both surfaces. The Activity is where the fight is played. Colors come from .ra-diagram in app.css. -->
<figure class="ra-diagram">
	<svg viewBox="0 0 1000 340" role="img" aria-label="How a duel reaches Discord and the Activity">
		<defs>
			<marker
				id="duelrendering-a"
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
				id="duelrendering-aa"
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
		<rect class="box-link" x="20" y="110" width="170" height="80" rx="8" /><text
			class="title"
			x="105"
			y="146"
			text-anchor="middle"
		>
			duels.Engine
		</text><text class="label" x="105" y="164" text-anchor="middle">after commit</text>
		<rect class="box" x="260" y="30" width="230" height="80" rx="8" /><text
			class="title"
			x="375"
			y="57"
			text-anchor="middle"
		>
			restRenderer
		</text><text class="label" x="375" y="75" text-anchor="middle">
			edits the message in place
		</text><text class="label" x="375" y="93" text-anchor="middle">Components V2 via embedv2</text>
		<rect class="box" x="560" y="30" width="190" height="80" rx="8" /><text
			class="title"
			x="655"
			y="57"
			text-anchor="middle"
		>
			Discord message
		</text><text class="label" x="655" y="75" text-anchor="middle">
			pending: Accept, Decline
		</text><text class="label" x="655" y="93" text-anchor="middle">active: bars + Join duel</text>
		<rect class="box" x="800" y="30" width="180" height="80" rx="8" /><text
			class="title"
			x="890"
			y="57"
			text-anchor="middle"
		>
			finished
		</text><text class="label" x="890" y="75" text-anchor="middle">outcome + recap line</text><text
			class="label"
			x="890"
			y="93"
			text-anchor="middle"
		>
			buttons cleared
		</text>
		<rect class="box-dust" x="260" y="190" width="230" height="90" rx="8" /><text
			class="title"
			x="375"
			y="213"
			text-anchor="middle"
		>
			live.duelRoom
		</text><text class="label" x="375" y="231" text-anchor="middle">
			polls DuelVersion every 1s
		</text><text class="label" x="375" y="249" text-anchor="middle">
			turns:lockA:lockB:status
		</text><text class="label" x="375" y="267" text-anchor="middle">changed: Replay, send</text>
		<rect class="box" x="560" y="190" width="190" height="90" rx="8" /><text
			class="title"
			x="655"
			y="213"
			text-anchor="middle"
		>
			websocket JSON
		</text><text class="label" x="655" y="231" text-anchor="middle">state, per viewer</text><text
			class="label"
			x="655"
			y="249"
			text-anchor="middle"
		>
			turn, last events
		</text><text class="label" x="655" y="267" text-anchor="middle">end, winner + recap</text>
		<rect class="box" x="800" y="190" width="180" height="90" rx="8" /><text
			class="title"
			x="890"
			y="222"
			text-anchor="middle"
		>
			Duel.svelte
		</text><text class="label" x="890" y="240" text-anchor="middle">
			fighters and spectators
		</text><text class="label" x="890" y="258" text-anchor="middle">pick → engine.Pick</text>
		<path marker-end="url(#duelrendering-a)" class="edge" d="M190 135 L260 75" />
		<path marker-end="url(#duelrendering-a)" class="edge" d="M490 70 L560 70" />
		<path marker-end="url(#duelrendering-a)" class="edge" d="M750 70 L800 70" />
		<path marker-end="url(#duelrendering-a)" class="edge" d="M190 170 L260 225" />
		<path marker-end="url(#duelrendering-a)" class="edge" d="M490 235 L560 235" />
		<path marker-end="url(#duelrendering-a)" class="edge" d="M750 235 L800 235" />
		<path marker-end="url(#duelrendering-a)" class="edge dashed" d="M890 280 V300 H105 V192" />
		<text class="label" x="520" y="326" text-anchor="middle">
			a pick goes straight to the engine, then the room polls at once
		</text>
	</svg>
	<figcaption>
		The same events feed both surfaces. The Activity is where the fight is played.
	</figcaption>
</figure>
