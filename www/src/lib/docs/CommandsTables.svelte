<script lang="ts">
	import { COMMAND_MENUS } from '#lib/content/commands.generated.js';

	// Sits under the commands page's intro. The prose styling comes from the
	// surrounding .ra-prose article; this component only arranges the data.
	const optionNote = 'text-ink-faint mt-1 text-sm [&_code]:text-[0.85em] [&_code]:font-normal';
</script>

{#each COMMAND_MENUS as menu (menu.name)}
	<section>
		<h2>{menu.name}</h2>
		{#each menu.commands as command (command.name)}
			<h3><code>/{command.name}</code></h3>
			{#if command.entries.length > 1}
				<ul>
					{#each command.entries as entry (entry.path)}
						<li>
							<code>/{entry.path}</code>
							{#if entry.description}
								<span>{entry.description}</span>
							{/if}
							{#if entry.options.length}
								<p class={optionNote}>
									{#each entry.options as option, i}
										{#if i > 0}
											<span aria-hidden="true">, </span>
										{/if}
										<code>{option.name}</code>
										<span>({option.type}{option.required ? '' : ', optional'})</span>
									{/each}
								</p>
							{/if}
						</li>
					{/each}
				</ul>
			{:else}
				{#if command.entries[0].description}
					<p>{command.entries[0].description}</p>
				{/if}
				{#if command.entries[0].options.length}
					<p class={optionNote}>
						{#each command.entries[0].options as option, i}
							{#if i > 0}
								<span aria-hidden="true">, </span>
							{/if}
							<code>{option.name}</code>
							<span>({option.type}{option.required ? '' : ', optional'})</span>
						{/each}
					</p>
				{/if}
			{/if}
		{/each}
	</section>
{/each}
