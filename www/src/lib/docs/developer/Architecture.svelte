<!-- Docs diagram: One process can run any mix of the three modules. Production runs them together; everything stores state in Postgres. Colors come from .ra-diagram in app.css. -->
<figure class="ra-diagram">
	<svg viewBox="0 0 1000 340" role="img" aria-label="Process and module map">
		<defs>
			<marker
				id="architecture-a"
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
				id="architecture-aa"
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
		<rect class="box" x="20" y="20" width="200" height="60" rx="8" /><text
			class="title"
			x="120"
			y="46"
			text-anchor="middle"
		>
			Discord
		</text><text class="label" x="120" y="64" text-anchor="middle">
			gateway · REST · Activities
		</text>
		<rect class="box" x="20" y="250" width="200" height="60" rx="8" /><text
			class="title"
			x="120"
			y="276"
			text-anchor="middle"
		>
			Browser
		</text><text class="label" x="120" y="294" text-anchor="middle">site · market · /docs</text>
		<rect class="box" x="20" y="140" width="200" height="60" rx="8" /><text
			class="title"
			x="120"
			y="166"
			text-anchor="middle"
		>
			Activity iframe
		</text><text class="label" x="120" y="184" text-anchor="middle">inside Discord</text>
		<rect class="box" x="270" y="10" width="470" height="320" rx="12" />
		<text class="label" x="285" y="32" text-anchor="start">
			cmd/bot (one binary, -modules=bot,web,game)
		</text>
		<rect class="box-torch" x="290" y="50" width="200" height="80" rx="8" /><text
			class="title"
			x="390"
			y="77"
			text-anchor="middle"
		>
			bot
		</text><text class="label" x="390" y="95" text-anchor="middle">
			slash commands, buttons
		</text><text class="label" x="390" y="113" text-anchor="middle">River job workers</text>
		<rect class="box-link" x="290" y="150" width="200" height="80" rx="8" /><text
			class="title"
			x="390"
			y="177"
			text-anchor="middle"
		>
			web
		</text><text class="label" x="390" y="195" text-anchor="middle">HTTP API, auth, SSE</text><text
			class="label"
			x="390"
			y="213"
			text-anchor="middle"
		>
			static www build
		</text>
		<rect class="box-dust" x="290" y="250" width="200" height="70" rx="8" /><text
			class="title"
			x="390"
			y="272"
			text-anchor="middle"
		>
			game
		</text><text class="label" x="390" y="290" text-anchor="middle">
			live hub: arena, duel
		</text><text class="label" x="390" y="308" text-anchor="middle">and Grimm rooms (ws)</text>
		<rect class="box-danger" x="520" y="50" width="200" height="80" rx="8" /><text
			class="title"
			x="620"
			y="77"
			text-anchor="middle"
		>
			engines
		</text><text class="label" x="620" y="95" text-anchor="middle">
			duels.Engine · pve.Engine
		</text><text class="label" x="620" y="113" text-anchor="middle">duel.Library (cards)</text>
		<rect class="box" x="520" y="150" width="200" height="80" rx="8" /><text
			class="title"
			x="620"
			y="177"
			text-anchor="middle"
		>
			domain packages
		</text><text class="label" x="620" y="195" text-anchor="middle">
			market, trades, dungeons,
		</text><text class="label" x="620" y="213" text-anchor="middle">missions, shop, ledger</text>
		<rect class="box-success" x="790" y="130" width="190" height="90" rx="8" /><text
			class="title"
			x="885"
			y="162"
			text-anchor="middle"
		>
			Postgres
		</text><text class="label" x="885" y="180" text-anchor="middle">models (ant + goose)</text><text
			class="label"
			x="885"
			y="198"
			text-anchor="middle"
		>
			River job queue
		</text>
		<path marker-end="url(#architecture-a)" class="edge" d="M220 50 L290 80" />
		<path marker-end="url(#architecture-a)" class="edge" d="M220 170 L290 190" />
		<path marker-end="url(#architecture-a)" class="edge" d="M220 280 L290 200" />
		<path marker-end="url(#architecture-a)" class="edge" d="M220 170 C 250 200, 260 260, 290 280" />
		<path marker-end="url(#architecture-a)" class="edge" d="M490 90 L520 90" />
		<path marker-end="url(#architecture-a)" class="edge" d="M490 190 L520 190" />
		<path marker-end="url(#architecture-a)" class="edge" d="M490 285 C 505 250, 505 150, 520 110" />
		<path marker-end="url(#architecture-a)" class="edge" d="M740 150 L790 165" />
		<path marker-end="url(#architecture-a)" class="edge" d="M720 90 C 760 100, 770 140, 790 150" />
	</svg>
	<figcaption>
		One process can run any mix of the three modules. Production runs them together; everything
		stores state in Postgres.
	</figcaption>
</figure>
