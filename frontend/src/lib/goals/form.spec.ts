import { describe, expect, it } from 'vitest';
import type { Goal, GoalEntry, Milestone } from '#lib/api/goals.js';
import {
	draftGoal,
	emptyGoalForm,
	entryChanges,
	entryForm,
	goalChanges,
	goalForm,
	milestoneChanges,
	milestoneForm,
	moved,
	movedWithin,
	newEntry,
	newGoal,
	newMilestone,
	percentChanges,
	percentForm
} from './form';

const goal: Goal = {
	id: 'g1',
	areaId: 'a1',
	title: 'Lari 500 km',
	description: 'Pelan saja',
	startDate: '2027-01-01',
	endDate: '2027-12-31',
	status: 'active',
	progressType: 'target',
	manualProgress: 0,
	targetValue: 500,
	unit: 'km',
	currentValue: 120.5,
	progress: 24,
	lastProgressAt: null,
	completedAt: null,
	archivedAt: null
};

describe('draftGoal', () => {
	// 02:00 on 26 December in Jakarta, so the day of the user is still the 25th.
	const night = new Date('2026-12-25T19:00:00Z');

	it('opens before the day has arrived from the backend', () => {
		expect(draftGoal(undefined, undefined, 'Asia/Jakarta', night).startDate).toBe('2026-12-25');
	});

	it('takes the day of the backend when it is there', () => {
		expect(draftGoal(undefined, '2026-12-24', 'Asia/Jakarta', night).startDate).toBe('2026-12-24');
	});

	it('keeps what was typed', () => {
		const typed = { ...emptyGoalForm('2026-12-01'), title: 'Run' };
		expect(draftGoal(typed, '2026-12-24', 'Asia/Jakarta', night)).toBe(typed);
	});
});

describe('newGoal', () => {
	const form = {
		...emptyGoalForm('2026-12-25'),
		areaId: 'a1',
		title: ' Lari ',
		endDate: '2027-12-31'
	};

	it('starts today and follows the milestones', () => {
		expect(newGoal(form)).toEqual({
			areaId: 'a1',
			title: 'Lari',
			description: '',
			startDate: '2026-12-25',
			endDate: '2027-12-31',
			progressType: 'auto'
		});
	});

	it('sends the target only for a goal with one', () => {
		const target = { ...form, targetValue: '1.500', unit: ' km ' };
		expect(newGoal(target)).not.toHaveProperty('targetValue');
		expect(newGoal({ ...target, progressType: 'target' })).toMatchObject({
			progressType: 'target',
			targetValue: 1500,
			unit: 'km'
		});
	});
});

describe('goalChanges', () => {
	it('is empty for an untouched form', () => {
		expect(goalChanges(goal, goalForm(goal))).toEqual({});
		const auto: Goal = { ...goal, progressType: 'auto', targetValue: null, unit: '' };
		expect(goalChanges(auto, goalForm(auto))).toEqual({});
	});

	it('returns only what differs', () => {
		const form = { ...goalForm(goal), title: ' Lari 600 km ', targetValue: '600' };
		expect(goalChanges(goal, form)).toEqual({ title: 'Lari 600 km', targetValue: 600 });
	});

	it('leaves the target alone when the goal gets another type', () => {
		expect(goalChanges(goal, { ...goalForm(goal), progressType: 'manual' })).toEqual({
			progressType: 'manual'
		});
	});

	it('sends the target together with the type', () => {
		const auto: Goal = { ...goal, progressType: 'auto', targetValue: null, unit: '' };
		const form = {
			...goalForm(auto),
			progressType: 'target' as const,
			targetValue: '10',
			unit: 'km'
		};
		expect(goalChanges(auto, form)).toEqual({
			progressType: 'target',
			targetValue: 10,
			unit: 'km'
		});
	});

	it('sends an emptied unit even when an older one may still be stored', () => {
		const auto: Goal = { ...goal, progressType: 'auto', targetValue: null, unit: '' };
		const form = { ...goalForm(auto), progressType: 'target' as const, targetValue: '10' };
		expect(goalChanges(auto, form)).toEqual({ progressType: 'target', targetValue: 10, unit: '' });
	});
});

describe('goalChanges of text', () => {
	it('does not count line breaks that the browser writes differently', () => {
		const stored = { ...goal, description: 'satu\r\ndua' };
		expect(goalChanges(stored, { ...goalForm(stored), description: 'satu\ndua' })).toEqual({});
	});
});

describe('amounts in a form', () => {
	const saving: Goal = { ...goal, targetValue: 15000000.5 };

	it('shows a stored amount without changing it', () => {
		expect(goalForm(saving).targetValue).toBe('15.000.000,5');
		expect(goalChanges(saving, goalForm(saving))).toEqual({});
		// The same amount, written differently.
		expect(goalChanges(saving, { ...goalForm(saving), targetValue: '15000000,50' })).toEqual({});
	});

	it('sends what the backend refuses when the text is not one number', () => {
		for (const targetValue of ['', 'lima', '1,500']) {
			const changes = goalChanges(saving, { ...goalForm(saving), targetValue });
			expect(changes).toEqual({ targetValue: 0 });
		}
		expect(newEntry({ value: '1,500', note: '', date: '2027-01-02' }).value).toBe(0);
	});
});

describe('percentChanges', () => {
	const manual: Goal = { ...goal, progressType: 'manual', manualProgress: 45 };

	it('returns the percentage only when it differs', () => {
		expect(percentChanges(manual, percentForm(manual))).toEqual({});
		expect(percentChanges(manual, { value: '0' })).toEqual({ manualProgress: 0 });
	});

	it('counts an emptied field as a change, and never as 0%', () => {
		expect(percentChanges(manual, { value: '' }).manualProgress).toBeLessThan(0);
	});
});

describe('milestones', () => {
	const milestone: Milestone = {
		id: 'm1',
		goalId: 'g1',
		title: '100 km pertama',
		dueDate: '2027-03-31',
		position: 0,
		progress: 0,
		celebrate: false,
		completedAt: null,
		archivedAt: null
	};

	it('sends no date for an empty one', () => {
		expect(newMilestone({ title: ' Satu ', dueDate: '', celebrate: true })).toEqual({
			title: 'Satu',
			dueDate: null,
			celebrate: true
		});
	});

	it('returns only what differs', () => {
		const form = milestoneForm(milestone);
		expect(milestoneChanges(milestone, form)).toEqual({});
		expect(milestoneChanges(milestone, { ...form, dueDate: '', celebrate: true })).toEqual({
			dueDate: null,
			celebrate: true
		});
	});
});

describe('entries', () => {
	const entry: GoalEntry = {
		id: 'e1',
		goalId: 'g1',
		value: 5.25,
		note: 'Pagi',
		date: '2027-01-02',
		createdAt: '',
		updatedAt: '',
		archivedAt: null
	};

	it('returns only what differs', () => {
		const form = entryForm(entry);
		expect(entryChanges(entry, form)).toEqual({});
		expect(entryChanges(entry, { ...form, value: '6', note: '' })).toEqual({ value: 6, note: '' });
	});

	it('counts an emptied field as a change, so that a refresh does not fill it again', () => {
		expect(entryChanges(entry, { ...entryForm(entry), value: '' })).toHaveProperty('value');
		expect(entryChanges(entry, { ...entryForm(entry), date: '' })).toHaveProperty('date');
	});

	it('does not count line breaks that the browser writes differently', () => {
		const stored = { ...entry, note: 'satu\r\ndua' };
		expect(entryChanges(stored, { ...entryForm(stored), note: 'satu\ndua' })).toEqual({});
	});

	it('builds a new entry', () => {
		expect(newEntry({ value: '5', note: 'x', date: '2027-01-02' })).toEqual({
			value: 5,
			note: 'x',
			date: '2027-01-02'
		});
	});
});

describe('moved', () => {
	it('moves one ID up or down', () => {
		expect(moved(['a', 'b', 'c'], 'b', -1)).toEqual(['b', 'a', 'c']);
		expect(moved(['a', 'b', 'c'], 'b', 1)).toEqual(['a', 'c', 'b']);
	});

	it('stops at the ends', () => {
		expect(moved(['a', 'b'], 'a', -1)).toEqual(['a', 'b']);
		expect(moved(['a', 'b'], 'b', 1)).toEqual(['a', 'b']);
		expect(moved(['a', 'b'], 'x', 1)).toEqual(['a', 'b']);
	});
});

describe('movedWithin', () => {
	it('skips the ones that are not shown, and leaves them where they are', () => {
		expect(movedWithin(['a', 'done', 'b', 'c'], ['a', 'b', 'c'], 'b', -1)).toEqual([
			'b',
			'done',
			'a',
			'c'
		]);
		expect(movedWithin(['a', 'done', 'b'], ['a', 'b'], 'a', -1)).toEqual(['a', 'done', 'b']);
	});
});
