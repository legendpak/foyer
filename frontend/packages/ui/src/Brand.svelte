<script lang="ts">
	interface Props {
		name: string;
	}
	let { name }: Props = $props();
</script>

<span class="flex items-center gap-2.5 text-lg font-semibold">
	<span
		aria-hidden="true"
		class="grid size-7 place-items-center rounded-lg bg-primary/15 text-base font-black text-primary"
	>
		F
	</span>
	{name}
</span>
