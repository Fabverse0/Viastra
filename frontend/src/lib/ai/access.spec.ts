import { describe, expect, it } from 'vitest';
import type { AiToken } from '#lib/api/ai.js';
import {
	accessChanges,
	accessForm,
	accessHints,
	accessProblem,
	blankAccess,
	isMoneyArea,
	newToken,
	tokenState,
	toggled
} from './access';

const token: AiToken = {
	id: 't1',
	name: 'Claude Code',
	status: 'active',
	kinds: ['tasks', 'goals'],
	areaIds: ['b', 'a'],
	withoutArea: false,
	mayPropose: false,
	createdAt: '2026-12-26T00:00:00Z',
	expiresAt: '2027-01-25T00:00:00Z',
	lastUsedAt: null,
	revokedAt: null
};

describe('a new token', () => {
	it('opens nothing by itself', () => {
		expect(blankAccess()).toEqual({
			name: '',
			kinds: [],
			areaIds: [],
			withoutArea: false,
			mayPropose: false
		});
	});

	it('names what is still missing, one thing at a time', () => {
		const form = blankAccess();
		expect(accessProblem(form, '')).toBe('name');
		form.name = '  ';
		expect(accessProblem(form, '30')).toBe('name');
		form.name = 'Codex';
		expect(accessProblem(form, '')).toBe('days');
		expect(accessProblem(form, '30')).toBe('access');
		expect(accessProblem({ ...form, mayPropose: true }, '30')).toBeUndefined();
		expect(accessProblem({ ...form, kinds: ['notes'] }, '30')).toBeUndefined();
	});

	it('is sent with exactly what was chosen', () => {
		const form = { ...blankAccess(), name: ' Codex ', kinds: ['notes' as const] };
		expect(newToken(form, '7')).toEqual({
			name: 'Codex',
			kinds: ['notes'],
			areaIds: [],
			withoutArea: false,
			mayPropose: false,
			expiresInDays: 7
		});
	});
});

describe('changing a token', () => {
	it('does not see another order as a change', () => {
		const form = accessForm(token);
		expect(form.kinds).toEqual(['goals', 'tasks']);
		expect(form.areaIds).toEqual(['a', 'b']);
		expect(accessChanges(token, form)).toEqual({});
	});

	it('sends only the fields that differ', () => {
		const form = accessForm(token);
		expect(accessChanges(token, { ...form, name: 'Claude Code ', kinds: ['goals'] })).toEqual({
			kinds: ['goals']
		});
		expect(accessChanges(token, { ...form, areaIds: [], mayPropose: true })).toEqual({
			areaIds: [],
			mayPropose: true
		});
	});
});

it('toggles a choice and keeps a fixed order', () => {
	expect(toggled(['b'], 'a', true)).toEqual(['a', 'b']);
	expect(toggled(['a', 'b'], 'a', true)).toEqual(['a', 'b']);
	expect(toggled(['a', 'b'], 'a', false)).toEqual(['b']);
	expect(toggled(['tasks'], 'goals', true, ['goals', 'tasks'])).toEqual(['goals', 'tasks']);
});

describe('accessHints', () => {
	const hints = (changes: object) => accessHints({ ...blankAccess(), ...changes });
	it('tells when a choice opens nothing', () => {
		expect(hints({ kinds: ['goals'] })).toEqual(['no_area']);
		expect(hints({ kinds: ['tasks'], withoutArea: true })).toEqual([]);
		// A goal always has an area.
		expect(hints({ kinds: ['goals'], withoutArea: true })).toEqual(['no_area']);
		expect(hints({ kinds: ['timeline'] })).toEqual(['timeline_alone']);
		expect(hints({ kinds: ['timeline', 'notes'] })).toEqual([]);
		expect(hints({ kinds: ['notes'], areaIds: ['a'] })).toEqual([]);
	});
});

describe('isMoneyArea', () => {
	it.each([
		['Keuangan', 'circle', true],
		['Finance', 'circle', true],
		['Dompet', 'wallet', true],
		['Tabungan rumah', 'circle', true],
		['Kuliah', 'graduation-cap', false]
	])('%s with %s', (name, icon, expected) => {
		expect(isMoneyArea({ name, icon })).toBe(expected);
	});
});

describe('tokenState', () => {
	it('follows the clock while the page stays open', () => {
		expect(tokenState(token, new Date('2027-01-24T23:59:59Z'))).toBe('active');
		expect(tokenState(token, new Date('2027-01-25T00:00:00Z'))).toBe('expired');
	});

	it('never makes a stopped token active again', () => {
		const early = new Date('2026-12-26T01:00:00Z');
		expect(tokenState({ ...token, status: 'revoked' }, early)).toBe('revoked');
		expect(tokenState({ ...token, status: 'expired' }, early)).toBe('expired');
	});
});
