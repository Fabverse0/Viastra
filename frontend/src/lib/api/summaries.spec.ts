import { expect, it, vi } from 'vitest';
import {
	getMorningSummary,
	getWeeklySummary,
	type MorningSummary,
	type WeeklySummary
} from './summaries';

const morning: MorningSummary = {
	empty: false,
	title: 'Rangkuman pagi: Rabu, 23 Desember',
	body: 'Fokus hari ini\n1. Lari pagi (selesai)',
	short: 'Hari ini: 1 fokus.',
	data: {
		date: '2026-12-23',
		focus: [{ id: 'run', title: 'Lari pagi', status: 'done', dueDate: null }],
		tasks: [],
		overdue: [{ id: 'file', title: 'Kirim berkas', status: 'open', dueDate: '2026-12-20' }],
		goals: [{ id: 'goal', title: 'Lari 500 km', endDate: '2026-12-31', progress: null }],
		inboxPending: 0,
		affirmation: null
	}
};

const weekly: WeeklySummary = {
	empty: true,
	title: 'Weekly summary: 14 Dec to 20 Dec',
	body: 'Nothing was recorded last week.',
	short: 'Nothing was recorded last week.',
	data: {
		periodStart: '2026-12-14',
		periodEnd: '2026-12-20',
		reviewCompleted: false,
		summary: {
			areas: [],
			activity: {
				tasksCompleted: 0,
				milestonesCompleted: 0,
				goalsCompleted: 0,
				notesCreated: 0,
				completedGoals: [],
				completedMilestones: []
			},
			mood: { average: null, daysRecorded: 0 },
			consistency: { done: 0, scheduled: 0, percent: null },
			achievements: { count: 0, items: [] },
			fulfilledWishes: { count: 0, items: [] }
		}
	}
};

it('gets the preview of the morning summary', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(morning));
	await expect(getMorningSummary({ fetchFn })).resolves.toEqual(morning);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/summaries/morning',
		expect.objectContaining({ method: 'GET' })
	);
});

it('gets the preview of the weekly summary', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(weekly));
	await expect(getWeeklySummary({ fetchFn })).resolves.toEqual(weekly);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/summaries/weekly',
		expect.objectContaining({ method: 'GET' })
	);
});
