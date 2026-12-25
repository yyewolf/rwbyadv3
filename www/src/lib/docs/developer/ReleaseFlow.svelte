<!-- Docs diagram: Merging to main ships an rc to preprod. Merging the promotion PR ships that release to prod. Colors come from .ra-diagram in app.css. -->
<figure class="ra-diagram">
	<svg viewBox="0 0 1000 255" role="img" aria-label="From a branch to prod">
		<defs>
			<marker
				id="releaseflow-a"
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
				id="releaseflow-aa"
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
		<rect class="box" x="20" y="40" width="150" height="60" rx="8" /><text
			class="title"
			x="95"
			y="66"
			text-anchor="middle"
		>
			feature branch
		</text><text class="label" x="95" y="84" text-anchor="middle">conventional commits</text>
		<rect class="box-torch" x="210" y="40" width="160" height="60" rx="8" /><text
			class="title"
			x="290"
			y="66"
			text-anchor="middle"
		>
			pull request
		</text><text class="label" x="290" y="84" text-anchor="middle">CI + player: line</text>
		<rect class="box-link" x="410" y="40" width="150" height="60" rx="8" /><text
			class="title"
			x="485"
			y="66"
			text-anchor="middle"
		>
			main
		</text><text class="label" x="485" y="84" text-anchor="middle">squash merge</text>
		<rect class="box" x="600" y="40" width="170" height="60" rx="8" /><text
			class="title"
			x="685"
			y="66"
			text-anchor="middle"
		>
			Release workflow
		</text><text class="label" x="685" y="84" text-anchor="middle">tag X.Y.Z-rc.N</text>
		<rect class="box-success" x="810" y="40" width="170" height="60" rx="8" /><text
			class="title"
			x="895"
			y="66"
			text-anchor="middle"
		>
			preprod
		</text><text class="label" x="895" y="84" text-anchor="middle">Flux, any rc</text>
		<rect class="box-dust" x="410" y="170" width="150" height="70" rx="8" /><text
			class="title"
			x="485"
			y="192"
			text-anchor="middle"
		>
			promotion PR
		</text><text class="label" x="485" y="210" text-anchor="middle">main + cut commit</text><text
			class="label"
			x="485"
			y="228"
			text-anchor="middle"
		>
			rebuilt on every push
		</text>
		<rect class="box" x="600" y="170" width="170" height="70" rx="8" /><text
			class="title"
			x="685"
			y="192"
			text-anchor="middle"
		>
			Promote workflow
		</text><text class="label" x="685" y="210" text-anchor="middle">
			retags the rc as X.Y.Z
		</text><text class="label" x="685" y="228" text-anchor="middle">prod approval</text>
		<rect class="box-success" x="810" y="170" width="170" height="70" rx="8" /><text
			class="title"
			x="895"
			y="201"
			text-anchor="middle"
		>
			prod
		</text><text class="label" x="895" y="219" text-anchor="middle">Flux, stable only</text>
		<path marker-end="url(#releaseflow-a)" class="edge" d="M170 70 L210 70" />
		<path marker-end="url(#releaseflow-a)" class="edge" d="M370 70 L410 70" />
		<path marker-end="url(#releaseflow-a)" class="edge" d="M560 70 L600 70" />
		<path marker-end="url(#releaseflow-a)" class="edge" d="M770 70 L810 70" />
		<path marker-end="url(#releaseflow-a)" class="edge dashed" d="M485 100 L485 170" />
		<text class="label" x="495" y="140" text-anchor="start">Promotion PR workflow</text>
		<path marker-end="url(#releaseflow-aa)" class="edge-accent" d="M560 205 L600 205" />
		<text class="label-accent" x="565" y="195" text-anchor="start">merge</text>
		<path marker-end="url(#releaseflow-a)" class="edge" d="M770 205 L810 205" />
		<path
			marker-end="url(#releaseflow-a)"
			class="edge dashed"
			d="M685 100 C 700 130, 700 150, 685 170"
		/>
		<text class="label" x="705" y="140" text-anchor="start">rc of the cut</text>
	</svg>
	<figcaption>
		Merging to main ships an rc to preprod. Merging the promotion PR ships that release to prod.
	</figcaption>
</figure>
