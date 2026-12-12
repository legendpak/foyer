<script>
	let { r } = $props();
	const tone = { available: 'bg-up/15 text-up', approved: 'bg-primary-soft text-primary', pending: 'bg-maint/15 text-maint' };
	const label = { available: 'Available', approved: 'Approved', pending: 'Pending' };
</script>

<li class="flex items-center justify-between gap-3 py-3">
	<span class="min-w-0"><span class="block truncate font-medium">{r.title}</span><span class="text-sm text-muted-fg">{r.when}</span></span>
	<span class="shrink-0 rounded-full px-2.5 py-0.5 text-xs font-semibold {tone[r.state]}">{label[r.state]}</span>
</li>
