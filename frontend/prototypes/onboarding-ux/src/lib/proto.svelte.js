// PROTOTYPE state: in memory only. Everything here is a stub; nothing talks to a real backend.
import { page } from '$app/state';
import { goto } from '$app/navigation';

const IN_APP_UA = /FBAN|FBAV|FB_IAB|Instagram|Line\/|MicroMessenger|Snapchat|TikTok|musical_ly|LinkedInApp|Twitter|GSA\//i;

export const proto = $state({
	memberName: 'Sam',
	kind: /** @type {'new'|'existing'} */ ('new'),
	inApp: typeof navigator !== 'undefined' && IN_APP_UA.test(navigator.userAgent),
	passkey: /** @type {'none'|'skipped'|'created'} */ ('none'),
	signedIn: false,
	mediaPasswordSet: false,
	inviteState: /** @type {'valid'|'expired'|'used'} */ ('valid')
});

export const VARIANTS = /** @type {const} */ ({
	A: 'Card stepper',
	B: 'Native screens',
	C: 'Checklist'
});

export function variant() {
	const v = page.url.searchParams.get('variant') ?? 'A';
	return v in VARIANTS ? v : 'A';
}

/** Keep ?variant= across navigation. */
export function href(path) {
	const v = page.url.searchParams.get('variant');
	return v ? `${path}${path.includes('?') ? '&' : '?'}variant=${v}` : path;
}

export function go(path) {
	return goto(href(path));
}

/** The onboarding steps a Member sees. Existing members skip the Media password. */
export function steps() {
	const s = [
		{ key: 'passkey', label: 'Create a passkey' },
		{ key: 'media-password', label: 'Set your media password' },
		{ key: 'done', label: 'Finished' }
	];
	return proto.kind === 'existing' ? s.filter((x) => x.key !== 'media-password') : s;
}

export const catalog = [
	{ id: 'media', name: 'Media', blurb: 'Films and shows', url: 'https://media.example.test', status: 'up', apps: true },
	{ id: 'requests', name: 'Requests', blurb: 'Ask for something new', url: 'https://requests.example.test', status: 'maintenance' },
	{ id: 'photos', name: 'Photos', blurb: 'Shared albums', url: 'https://photos.example.test', status: 'up' },
	{ id: 'files', name: 'Files', blurb: 'Shared drive', url: 'https://files.example.test', status: 'down' },
	{ id: 'books', name: 'Books', blurb: 'E-books and audiobooks', url: 'https://books.example.test', status: 'unknown' }
];

export const notices = [
	{
		id: 1,
		kind: 'maintenance',
		title: 'Requests is being upgraded',
		body: 'Requests will be back by 18:00. Media keeps working.',
		ends: 'Today, 18:00',
		services: ['requests']
	},
	{
		id: 2,
		kind: 'incident',
		title: 'Files is down',
		body: "We're looking into it. Your files are safe.",
		ends: 'Tomorrow, 09:00',
		services: ['files']
	}
];

export const STATUS_LABEL = { up: 'Working', down: 'Down', maintenance: 'Maintenance', unknown: 'Unknown' };
