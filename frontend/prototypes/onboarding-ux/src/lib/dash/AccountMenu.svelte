<script>
	// Avatar → Popover with the Member's name, a theme Select and sign out.
	import { Avatar, AvatarFallback } from '@ui-sdk/svelte/avatar';
	import { Button } from '@ui-sdk/svelte/button';
	import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from '@ui-sdk/svelte/popover';
	import { Select, SelectContent, SelectItem, SelectLabel, SelectTrigger, SelectValue } from '@ui-sdk/svelte/select';
	import { Separator } from '@ui-sdk/svelte/separator';
	import { go, proto } from '#lib/proto.svelte.js';
	let scheme = $state('system');
	$effect(() => {
		if (scheme === 'system') delete document.documentElement.dataset.scheme;
		else document.documentElement.dataset.scheme = scheme;
	});
</script>

<Popover>
	<PopoverTrigger aria-label="Account" class="rounded-full p-0">
		<Avatar><AvatarFallback>{proto.memberName[0]}</AvatarFallback></Avatar>
	</PopoverTrigger>
	<PopoverContent>
		<PopoverTitle>{proto.memberName}</PopoverTitle>
		<p data-slot="hint">Member · {proto.kind}</p>
		<Separator />
		<Select bind:value={scheme} items={[{ value: 'system', label: 'System' }, { value: 'light', label: 'Light' }, { value: 'dark', label: 'Dark' }]}>
			<SelectLabel>Appearance</SelectLabel>
			<SelectTrigger><SelectValue /></SelectTrigger>
			<SelectContent>
				<SelectItem value="system">System</SelectItem>
				<SelectItem value="light">Light</SelectItem>
				<SelectItem value="dark">Dark</SelectItem>
			</SelectContent>
		</Select>
		<Separator />
		<Button onclick={() => { proto.signedIn = false; go('/invite'); }}>Sign out</Button>
	</PopoverContent>
</Popover>
