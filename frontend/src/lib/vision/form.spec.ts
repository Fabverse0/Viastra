import { describe, expect, it } from 'vitest';
import type { Affirmation, VisionItem, Wish } from '#lib/api/manifesting.js';
import {
	affirmationChanges,
	affirmationForm,
	emptyVisionForm,
	emptyWishForm,
	newVisionItem,
	newWish,
	parsePrice,
	visionChanges,
	visionForm,
	webAddress,
	wishChanges,
	wishForm
} from './form';

const wish: Wish = {
	id: 'w1',
	title: 'Keyboard',
	description: 'Yang\r\nsenyap',
	url: 'https://toko.example/keyboard',
	estimatedPrice: 1250000.5,
	rewardGoal: { id: 'g1', title: 'Lari 500 km', status: 'active', archivedAt: null },
	locked: true,
	promotedGoal: null,
	fulfilledAt: null,
	createdAt: '2026-12-01T00:00:00Z',
	updatedAt: '2026-12-01T00:00:00Z',
	archivedAt: null
};

const item: VisionItem = {
	id: 'v1',
	title: 'Rumah dekat laut',
	description: '',
	areaId: 'a1',
	imageUrl: 'https://foto.example/laut.jpg',
	position: 1,
	createdAt: '2026-12-01T00:00:00Z',
	updatedAt: '2026-12-01T00:00:00Z',
	archivedAt: null
};

describe('parsePrice', () => {
	it.each([
		['15000', 15000],
		['15.000', 15000],
		['15,000', 15000],
		['15.000.000', 15000000],
		['15.000.000,5', 15000000.5],
		['15,000,000.50', 15000000.5],
		['12,5', 12.5],
		['12.5', 12.5],
		['0,01', 0.01],
		[' Rp 1.250.000 ', 1250000],
		['999.999.999.999,99', 999999999999.99]
	])('reads %s', (text, price) => expect(parsePrice(text)).toBe(price));

	it('keeps nothing apart from zero', () => {
		expect(parsePrice('')).toBeNull();
		expect(parsePrice('  ')).toBeNull();
		expect(parsePrice('0')).toBeUndefined();
	});

	it.each(['abc', '-5', '1.2345', '15.00.000', '1.000,555', '0.500', '1e5', '1000000000000'])(
		'refuses %s',
		(text) => expect(parsePrice(text)).toBeUndefined()
	);
});

describe('webAddress', () => {
	it('keeps a complete address and completes a short one', () => {
		expect(webAddress(' https://toko.example/a?b=1 ')).toBe('https://toko.example/a?b=1');
		expect(webAddress('toko.example/a')).toBe('https://toko.example/a');
		expect(webAddress('')).toBeNull();
	});

	it.each(['javascript:alert(1)', 'data:image/png;base64,aa', 'ftp://a.example', 'keyboard'])(
		'refuses %s',
		(text) => expect(webAddress(text)).toBeUndefined()
	);

	it('makes a stray percent sign readable, but leaves the query as it is stored', () => {
		expect(webAddress('https://toko.example/promo-50%-off#5%')).toBe(
			'https://toko.example/promo-50%25-off#5%25'
		);
		const stored = 'https://toko.example/a%20b?diskon=50%&x=1#c%25';
		expect(webAddress(stored)).toBe(stored);
	});

	it('refuses more than the 2,000 characters that are stored', () => {
		const start = 'https://a.example/';
		expect(webAddress(start + 'a'.repeat(2000 - start.length))).toHaveLength(2000);
		expect(webAddress(start + 'a'.repeat(2001 - start.length))).toBeUndefined();
	});

	it('refuses spaces and passwords, which the backend does not store', () => {
		expect(webAddress('https://a.example/a b')).toBeUndefined();
		expect(webAddress('https://me:secret@a.example')).toBeUndefined();
	});
});

describe('wishes', () => {
	it('has no changes right after opening, also with a stored \\r\\n', () => {
		expect(wishChanges(wish, wishForm(wish))).toEqual({});
		const typed = { ...wishForm(wish), description: 'Yang\nsenyap' };
		expect(wishChanges(wish, typed)).toEqual({});
	});

	it('sends only what changed', () => {
		const form = { ...wishForm(wish), price: '2.000.000', rewardGoalId: '' };
		expect(wishChanges(wish, form)).toEqual({ estimatedPrice: 2000000, rewardGoalId: null });
	});

	it('empties a price and an address on purpose only', () => {
		const form = { ...wishForm(wish), price: '', url: '' };
		expect(wishChanges(wish, form)).toEqual({ estimatedPrice: null, url: null });
		// The backend refuses these, so a typing mistake never empties what is stored.
		const wrong = { ...wishForm(wish), price: 'lima', url: 'a b' };
		expect(wishChanges(wish, wrong)).toEqual({ estimatedPrice: -1, url: 'a b' });
	});

	it('creates one from only a title', () => {
		expect(newWish({ ...emptyWishForm(), title: ' Sepeda ' })).toEqual({
			title: 'Sepeda',
			description: '',
			url: null,
			estimatedPrice: null,
			rewardGoalId: null
		});
	});
});

describe('vision items', () => {
	it('sends only what changed', () => {
		expect(visionChanges(item, visionForm(item))).toEqual({});
		const form = { ...visionForm(item), areaId: '', imageUrl: 'foto.example/b.jpg' };
		expect(visionChanges(item, form)).toEqual({
			areaId: null,
			imageUrl: 'https://foto.example/b.jpg'
		});
	});

	it('creates one without a picture', () => {
		expect(newVisionItem({ ...emptyVisionForm(), title: 'Tenang' })).toEqual({
			title: 'Tenang',
			description: '',
			areaId: null,
			imageUrl: null
		});
	});
});

describe('affirmations', () => {
	const affirmation = { content: 'Aku cukup.\nHari ini juga.' } as Affirmation;
	it('ignores spaces around the text, which the backend cuts off', () => {
		const form = affirmationForm(affirmation);
		expect(affirmationChanges(affirmation, { content: `${form.content}\n ` })).toEqual({});
		expect(affirmationChanges(affirmation, { content: ' Baru ' })).toEqual({ content: 'Baru' });
	});
});
