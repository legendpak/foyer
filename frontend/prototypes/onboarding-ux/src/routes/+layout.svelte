<script>
	import '../app.css';
	import Switcher from '#lib/Switcher.svelte';
	import { toast } from '#lib/toast.js';
	import { Toast, ToastDescription, ToastRegion, ToastTitle } from '@ui-sdk/svelte/toast';
	let { children } = $props();
</script>

{@render children()}

<!-- Top on phones: a bottom toast covers the pinned primary button (variant B) and the bottom tabs. -->
<ToastRegion toaster={toast} side="top" align="center">
	<Toast>
		<div data-slot="stack">
			<ToastTitle />
			<ToastDescription />
		</div>
	</Toast>
</ToastRegion>

<Switcher />
