<!-- Docs diagram: applyDamage in damage.go. Burn and bleed have no attacker: only the defender's hooks run. Colors come from .ra-diagram in app.css. -->
<figure class="ra-diagram">
	<svg viewBox="0 0 1174 238" role="img" aria-label="The damage pipeline">
		<defs>
			<marker
				id="damagepipeline-a"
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
				id="damagepipeline-aa"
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
		<rect class="box" x="8" y="40" width="150" height="64" rx="8" /><text
			class="title"
			x="83"
			y="68"
			text-anchor="middle"
		>
			amount
		</text><text class="label" x="83" y="86" text-anchor="middle">power × damage / 100</text>
		<rect class="box-torch" x="176" y="40" width="150" height="64" rx="8" /><text
			class="title"
			x="251"
			y="68"
			text-anchor="middle"
		>
			clash boost
		</text><text class="label" x="251" y="86" text-anchor="middle">× 1.10 for the winner</text>
		<rect class="box-dust" x="344" y="40" width="150" height="64" rx="8" /><text
			class="title"
			x="419"
			y="68"
			text-anchor="middle"
		>
			before_hit
		</text><text class="label" x="419" y="86" text-anchor="middle">attacker, then defender</text>
		<rect class="box" x="512" y="40" width="150" height="64" rx="8" /><text
			class="title"
			x="587"
			y="68"
			text-anchor="middle"
		>
			armor
		</text><text class="label" x="587" y="86" text-anchor="middle">× 100 / (100 + armor)</text>
		<rect class="box" x="680" y="40" width="150" height="64" rx="8" /><text
			class="title"
			x="755"
			y="68"
			text-anchor="middle"
		>
			guard
		</text><text class="label" x="755" y="86" text-anchor="middle">× (100 − guard) / 100</text>
		<rect class="box-link" x="848" y="40" width="150" height="64" rx="8" /><text
			class="title"
			x="923"
			y="68"
			text-anchor="middle"
		>
			aura, then health
		</text><text class="label" x="923" y="86" text-anchor="middle">aura soaks first</text>
		<rect class="box-dust" x="1016" y="40" width="150" height="64" rx="8" /><text
			class="title"
			x="1091"
			y="59"
			text-anchor="middle"
		>
			after hooks
		</text><text class="label" x="1091" y="77" text-anchor="middle">on_death once</text><text
			class="label"
			x="1091"
			y="95"
			text-anchor="middle"
		>
			on_hit, on_damaged
		</text>
		<path marker-end="url(#damagepipeline-a)" class="edge" d="M158 72 L176 72" />
		<path marker-end="url(#damagepipeline-a)" class="edge" d="M326 72 L344 72" />
		<path marker-end="url(#damagepipeline-a)" class="edge" d="M494 72 L512 72" />
		<path marker-end="url(#damagepipeline-a)" class="edge" d="M662 72 L680 72" />
		<path marker-end="url(#damagepipeline-a)" class="edge" d="M830 72 L848 72" />
		<path marker-end="url(#damagepipeline-a)" class="edge" d="M998 72 L1016 72" />
		<text class="label" x="419" y="124" text-anchor="middle">hit.amount</text>
		<text class="label" x="419" y="139" text-anchor="middle">is writable</text>
		<text class="label" x="587" y="124" text-anchor="middle">skipped for burn</text>
		<text class="label" x="587" y="139" text-anchor="middle">and ignore_armor</text>
		<text class="label" x="755" y="124" text-anchor="middle">attack, semblance</text>
		<text class="label" x="755" y="139" text-anchor="middle">and script only</text>
		<text class="label" x="923" y="124" text-anchor="middle">pierce_aura:</text>
		<text class="label" x="923" y="139" text-anchor="middle">health only</text>
		<text class="label" x="1091" y="124" text-anchor="middle">final amount,</text>
		<text class="label" x="1091" y="139" text-anchor="middle">read only</text>
		<path
			marker-end="url(#damagepipeline-aa)"
			class="edge-accent dashed"
			d="M1091 150 C 1081 205, 439 210, 419 150"
		/>
		<text class="label-accent" x="587" y="226" text-anchor="middle">
			damage asked for by a hook re-enters at depth + 1; from depth 3 on, hooks are skipped
		</text>
	</svg>
	<figcaption>
		applyDamage in damage.go. Burn and bleed have no attacker: only the defender's hooks run.
	</figcaption>
</figure>
