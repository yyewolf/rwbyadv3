<!-- Docs diagram: The duels.status column. Transitions live in state.go as pure functions over a copy of the row. Colors come from .ra-diagram in app.css. -->
<figure class="ra-diagram">
	<svg viewBox="0 0 1000 330" role="img" aria-label="Duel status state machine">
		<defs>
			<marker
				id="duellifecycle-a"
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
				id="duellifecycle-aa"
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
		<rect class="box-torch" x="40" y="130" width="150" height="60" rx="30" /><text
			class="title"
			x="115"
			y="165"
			text-anchor="middle"
		>
			pending
		</text>
		<rect class="box-link" x="400" y="130" width="160" height="60" rx="30" /><text
			class="title"
			x="480"
			y="165"
			text-anchor="middle"
		>
			active
		</text>
		<rect class="box-success" x="780" y="130" width="170" height="60" rx="30" /><text
			class="title"
			x="865"
			y="165"
			text-anchor="middle"
		>
			finished
		</text>
		<rect class="box" x="40" y="20" width="150" height="50" rx="25" /><text
			class="title"
			x="115"
			y="50"
			text-anchor="middle"
		>
			declined
		</text>
		<rect class="box" x="40" y="260" width="150" height="50" rx="25" /><text
			class="title"
			x="115"
			y="290"
			text-anchor="middle"
		>
			expired
		</text>
		<path marker-end="url(#duellifecycle-a)" class="edge" d="M190 160 L400 160" />
		<text class="title" x="295" y="150" text-anchor="middle">Accept</text>
		<text class="label" x="295" y="180" text-anchor="middle">snapshot cards, roll seed</text>
		<path marker-end="url(#duellifecycle-a)" class="edge" d="M115 130 L115 70" />
		<text class="label" x="125" y="104" text-anchor="start">Decline</text>
		<path marker-end="url(#duellifecycle-a)" class="edge" d="M115 190 L115 260" />
		<text class="label" x="125" y="230" text-anchor="start">duel_expire job, 5 min</text>
		<path marker-end="url(#duellifecycle-a)" class="edge" d="M560 160 L780 160" />
		<path marker-end="url(#duellifecycle-a)" class="edge" d="M450 130 C 410 60, 540 60, 505 128" />
		<text class="label" x="480" y="52" text-anchor="middle">
			both picks in, nobody down: next turn
		</text>
		<text class="title" x="600" y="210" text-anchor="start">end_reason</text>
		<text class="label" x="600" y="228" text-anchor="start">knockout: someone hit 0 health</text>
		<text class="label" x="600" y="246" text-anchor="start">
			turn_cap: 50 turns, best health share wins
		</text>
		<text class="label" x="600" y="264" text-anchor="start">forfeit: /duel forfeit</text>
		<text class="label" x="600" y="282" text-anchor="start">
			timeout: two missed turns in a row
		</text>
		<text class="label" x="600" y="300" text-anchor="start">script_error: a draw, no rewards</text>
	</svg>
	<figcaption>
		The duels.status column. Transitions live in state.go as pure functions over a copy of the row.
	</figcaption>
</figure>
