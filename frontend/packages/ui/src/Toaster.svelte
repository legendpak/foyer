<script lang="ts">
	import {
		Toast,
		ToastAction,
		ToastDescription,
		ToastRegion,
		ToastTitle,
	} from '@ui-sdk/svelte/toast';
</script>

<!-- At the top: at the bottom a toast covers the button that a phone screen pins there. -->
<ToastRegion side="top" align="center">
	<Toast class="bg-muted">
		<div class="min-w-0 flex-1">
			<ToastTitle />
			<ToastDescription />
		</div>
		<ToastAction />
	</Toast>
</ToastRegion>
