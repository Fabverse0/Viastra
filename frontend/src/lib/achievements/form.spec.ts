import { expect, it } from 'vitest';
import { achievementChanges, achievementForm, blankAchievement, newAchievement } from './form';

const stored = { title: 'Juara dua', date: '2026-12-01', areaId: 'a1', description: 'Satu\r\nDua' };

it('has no changes until something differs', () => {
	expect(achievementChanges(stored, achievementForm(stored))).toEqual({});
	expect(
		achievementChanges(stored, { ...achievementForm(stored), description: 'Satu\nDua' })
	).toEqual({});
	expect(achievementChanges(stored, { ...achievementForm(stored), title: ' Juara dua ' })).toEqual(
		{}
	);
});

it('sends only what was changed, so that the rest keeps following the goal', () => {
	const form = achievementForm(stored);
	expect(achievementChanges(stored, { ...form, title: 'Juara satu' })).toEqual({
		title: 'Juara satu'
	});
	expect(achievementChanges(stored, { ...form, areaId: '' })).toEqual({ areaId: null });
	expect(achievementChanges(stored, { ...form, date: '2026-11-30', description: '' })).toEqual({
		date: '2026-11-30',
		description: ''
	});
});

it('leaves out the date of today, which the server knows better', () => {
	const blank = blankAchievement('2026-12-26');
	const form = { ...achievementForm(blank), title: ' Sertifikat Go ' };
	expect(newAchievement(blank, form)).toEqual({
		title: 'Sertifikat Go',
		description: '',
		areaId: null
	});
	expect(newAchievement(blank, { ...form, date: '2026-12-20', areaId: 'a1' })).toEqual({
		title: 'Sertifikat Go',
		description: '',
		areaId: 'a1',
		date: '2026-12-20'
	});
});
