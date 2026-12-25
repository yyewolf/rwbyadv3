<!-- Docs diagram: Rules.Clash.Beats. A semblance and a zero power attack never clash. Colors come from .ra-diagram in app.css. -->
<figure class="ra-diagram ra-diagram-narrow">
	<svg viewBox="0 0 400 300" role="img" aria-label="Clash types">
		<defs>
			<marker
				id="clashtriangle-a"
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
				id="clashtriangle-aa"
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
		<circle class="box-danger" cx="200" cy="60" r="44" /><text
			class="title"
			x="200"
			y="66"
			text-anchor="middle"
		>
			dash
		</text>
		<circle class="box-link" cx="80" cy="240" r="44" /><text
			class="title"
			x="80"
			y="246"
			text-anchor="middle"
		>
			ranged
		</text>
		<circle class="box-torch" cx="320" cy="240" r="44" /><text
			class="title"
			x="320"
			y="246"
			text-anchor="middle"
		>
			melee
		</text>
		<path marker-end="url(#clashtriangle-a)" class="edge" d="M170 95 L105 200" />
		<text class="label" x="100" y="140" text-anchor="start">beats</text>
		<path marker-end="url(#clashtriangle-a)" class="edge" d="M125 240 L275 240" />
		<text class="label" x="185" y="232" text-anchor="start">beats</text>
		<path marker-end="url(#clashtriangle-a)" class="edge" d="M300 200 L230 95" />
		<text class="label" x="280" y="140" text-anchor="start">beats</text>
	</svg>
	<figcaption>Rules.Clash.Beats. A semblance and a zero power attack never clash.</figcaption>
</figure>
