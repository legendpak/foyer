<script lang="ts">
	import '../app.css';
	import { ColorSchemeToggle } from '@foyer/ui/color-scheme';
	import { AppShell } from '@foyer/ui/shell';

	let { children } = $props();
</script>

<AppShell name="Foyer Admin" {children}>
	{#snippet actions()}
		<ColorSchemeToggle />
	{/snippet}
</AppShell>
