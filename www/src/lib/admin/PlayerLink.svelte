<script lang="ts">
	interface Props {
		/** The player's Discord id — the drill-down's address. */
		id: string;
		/** The name to show; the id's short form when there is none. */
		name?: string;
		class?: string;
	}

	let { id, name, class: extra = '' }: Props = $props();

	// A Discord id is long; its first digits are enough to tell players apart
	// in a table, and the full one sits in the href and the hover title.
	const shown = $derived(name && name.length > 0 ? name : `${id.slice(0, 8)}…`);
</script>

<a
	href="/admin/monitoring/players/?id={id}"
	title={name && name.length > 0 ? id : `Player ${id}`}
	class="text-torch-bright hover:underline {extra}"
>
	{shown}
</a>
