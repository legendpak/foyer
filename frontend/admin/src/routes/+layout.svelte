<script lang="ts">
	import '../app.css';
	import { ColorSchemeToggle } from '@foyer/ui/color-scheme';
	import { AppShell } from '@foyer/ui/shell';
	import type { Snippet } from 'svelte';

	interface Props {
		children: Snippet;
	}
	let { children }: Props = $props();
</script>

<AppShell name="Foyer Admin" {children}>
	{#snippet actions()}
		<ColorSchemeToggle />
	{/snippet}
</AppShell>
