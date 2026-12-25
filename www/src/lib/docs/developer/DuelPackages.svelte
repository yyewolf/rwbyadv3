<!-- Docs diagram: Arrows point at what is imported. internal/duel knows nothing about players, Discord or the database. Colors come from .ra-diagram in app.css. -->
<figure class="ra-diagram">
	<svg viewBox="0 0 1000 370" role="img" aria-label="Duel package dependencies">
		<defs>
			<marker
				id="duelpackages-a"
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
				id="duelpackages-aa"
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
		<rect class="box" x="20" y="20" width="200" height="54" rx="8" /><text
			class="title"
			x="120"
			y="43"
			text-anchor="middle"
		>
			commands/duels
		</text><text class="label" x="120" y="61" text-anchor="middle">/duel challenge · buttons</text>
		<rect class="box" x="250" y="20" width="200" height="54" rx="8" /><text
			class="title"
			x="350"
			y="43"
			text-anchor="middle"
		>
			live
		</text><text class="label" x="350" y="61" text-anchor="middle">Activity websocket rooms</text>
		<rect class="box" x="480" y="20" width="200" height="54" rx="8" /><text
			class="title"
			x="580"
			y="43"
			text-anchor="middle"
		>
			pve
		</text><text class="label" x="580" y="61" text-anchor="middle">solo Grimm fights</text>
		<rect class="box" x="710" y="20" width="200" height="54" rx="8" /><text
			class="title"
			x="810"
			y="43"
			text-anchor="middle"
		>
			cmd/duelsim
		</text><text class="label" x="810" y="61" text-anchor="middle">
			fight · bench · matrix · check
		</text>
		<rect class="box-link" x="150" y="150" width="380" height="70" rx="8" /><text
			class="title"
			x="340"
			y="181"
			text-anchor="middle"
		>
			internal/duels
		</text><text class="label" x="340" y="199" text-anchor="middle">
			Engine · State · FightCache · rewards · views
		</text>
		<rect class="box-danger" x="300" y="285" width="400" height="70" rx="8" /><text
			class="title"
			x="500"
			y="316"
			text-anchor="middle"
		>
			internal/duel
		</text><text class="label" x="500" y="334" text-anchor="middle">
			Fight · Resolve · applyDamage · Library · ai.Greedy
		</text>
		<rect class="box" x="760" y="150" width="200" height="54" rx="8" /><text
			class="title"
			x="860"
			y="173"
			text-anchor="middle"
		>
			cmd/bot
		</text><text class="label" x="860" y="191" text-anchor="middle">
			Check + NewLibrary at boot
		</text>
		<rect class="box" x="760" y="285" width="200" height="70" rx="8" /><text
			class="title"
			x="860"
			y="316"
			text-anchor="middle"
		>
			internal/cards
		</text><text class="label" x="860" y="334" text-anchor="middle">cards/yml: yaml + .star</text>
		<rect class="box" x="20" y="285" width="220" height="70" rx="8" /><text
			class="title"
			x="130"
			y="316"
			text-anchor="middle"
		>
			models · ledger · jobs
		</text><text class="label" x="130" y="334" text-anchor="middle">duels row · liens · River</text>
		<path marker-end="url(#duelpackages-a)" class="edge" d="M120 74 L260 150" />
		<path marker-end="url(#duelpackages-a)" class="edge" d="M350 74 L345 150" />
		<path marker-end="url(#duelpackages-a)" class="edge" d="M560 74 L470 150" />
		<path marker-end="url(#duelpackages-a)" class="edge" d="M610 74 L560 285" />
		<path marker-end="url(#duelpackages-a)" class="edge" d="M810 74 L650 285" />
		<path marker-end="url(#duelpackages-a)" class="edge" d="M400 220 L460 285" />
		<path marker-end="url(#duelpackages-a)" class="edge" d="M220 220 L160 285" />
		<path marker-end="url(#duelpackages-a)" class="edge" d="M860 204 L700 300" />
		<path marker-end="url(#duelpackages-a)" class="edge" d="M860 204 L860 285" />
		<path marker-end="url(#duelpackages-a)" class="edge" d="M700 320 L760 320" />
	</svg>
	<figcaption>
		Arrows point at what is imported. internal/duel knows nothing about players, Discord or the
		database.
	</figcaption>
</figure>
