<script lang="ts">
	import {
		Toast,
		ToastAction,
		ToastClose,
		ToastDescription,
		ToastRegion,
		ToastTitle,
	} from '@ui-sdk/svelte/toast';
</script>

<!-- At the top: at the bottom a toast covers the button that a phone screen pins there. -->
<ToastRegion side="top" align="center">
	{#snippet children(item)}
		<Toast>
			<div class="min-w-0 flex-1">
				<ToastTitle />
				<ToastDescription />
			</div>
			{#if item.cancel}
				{const label = item.cancel.label}
				<!-- web.css draws a cross on this part, which the label replaces. -->
				<ToastClose
					action={item.cancel.onCancel}
					class="h-7 w-auto px-2.5 text-base before:content-none after:content-none"
				>
					{#if typeof label === 'string'}{label}{:else}{@render label()}{/if}
				</ToastClose>
			{/if}
			<ToastAction />
		</Toast>
	{/snippet}
</ToastRegion>
