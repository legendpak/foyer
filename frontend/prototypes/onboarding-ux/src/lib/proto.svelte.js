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

// Onboarding is always the checklist. Variants only change the home page.
export const VARIANTS = /** @type {const} */ ({
	A: 'Shelves',
	B: 'Stats first'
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

// Sidebar links only: no per-service status on the home page.
export const catalog = [
	{ id: 'media', name: 'Media', url: 'https://media.example.test', icon: 'tv' },
	{ id: 'requests', name: 'Requests', url: 'https://requests.example.test', icon: 'inbox' },
	{ id: 'photos', name: 'Photos', url: 'https://photos.example.test', icon: 'image' },
	{ id: 'books', name: 'Books', url: 'https://books.example.test', icon: 'book' }
];

// Media stubs. Made-up titles; posters are generated placeholders (no images, CSP-safe).
export const continueWatching = [
	{ id: 'c1', title: 'The Lantern Keepers', sub: 'S02 E04 · Low Tide', progress: 35, left: '23m left', kind: 'show' },
	{ id: 'c2', title: 'Northbound', sub: 'Film · 2025', progress: 70, left: '31m left', kind: 'movie' },
	{ id: 'c3', title: 'Glass Orchard', sub: 'S01 E08 · Frost', progress: 10, left: '48m left', kind: 'show' }
];

export const recentlyAdded = {
	movies: [
		{ id: 'm1', title: 'Northbound', added: '1d ago' },
		{ id: 'm2', title: 'Paper Moons', added: '3d ago' },
		{ id: 'm3', title: 'The Quiet Hour', added: '6d ago' },
		{ id: 'm4', title: 'Saltwater', added: '9d ago' },
		{ id: 'm5', title: 'Ember & Ash', added: '12d ago' }
	],
	shows: [
		{ id: 's1', title: 'The Lantern Keepers', added: '1d ago', badge: '4 new' },
		{ id: 's2', title: 'Glass Orchard', added: '1d ago', badge: '2 new' },
		{ id: 's3', title: 'Harbour Lights', added: '4d ago', badge: '10 new' },
		{ id: 's4', title: 'Midnight Signal', added: '8d ago' }
	]
};

export const myRequests = [
	{ id: 'r1', title: 'Paper Moons', state: 'available', when: 'Ready to watch' },
	{ id: 'r2', title: 'Copper Coast', state: 'approved', when: 'Downloading' },
	{ id: 'r3', title: 'The Long Field', state: 'pending', when: 'Waiting for approval' }
];

export const myStats = {
	'7d': { plays: 6, watch: '7h 10m', requests: 1, added: 41 },
	'30d': { plays: 23, watch: '26h 40m', requests: 3, added: 250 },
	all: { plays: 412, watch: '391h', requests: 28, added: 4400 }
};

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
		title: 'Photos is down',
		body: "We're looking into it. Your photos are safe.",
		ends: 'Tomorrow, 09:00',
		services: ['photos']
	}
];

