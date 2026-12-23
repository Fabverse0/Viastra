import { expect, it, vi } from 'vitest';
import { clientId } from './client';
import {
	createAchievement,
	getAchievement,
	listAchievements,
	patchAchievement,
	type Achievement,
	type AchievementPage
} from './achievements';

const achievement: Achievement = {
	id: 'example',
	title: 'Won a contest',
	description: '**First** place',
	date: '2027-03-04',
	areaId: null,
	source: 'manual',
	goalId: null,
	milestoneId: null,
	evidence: [{ label: 'Certificate', url: 'https://example.com/certificate' }],
	inCv: true,
	inPortfolio: false,
	linkedinPostedOn: null,
	createdAt: '2027-03-04T05:00:00Z',
	updatedAt: '2027-03-04T05:00:00Z',
	archivedAt: null
};

it('lists achievements with filters, keeping those that are false', async () => {
	const automatic: Achievement = { ...achievement, source: 'auto', goalId: 'goal' };
	const page: AchievementPage = { achievements: [achievement, automatic], nextCursor: 'next' };
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(page));
	await expect(
		listAchievements(
			{ year: 2027, source: 'auto', inCv: false, posted: true, limit: 2, cursor: 'previous+' },
			{ fetchFn }
		)
	).resolves.toEqual(page);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/achievements?year=2027&source=auto&inCv=false&posted=true&limit=2&cursor=previous%2B',
		expect.objectContaining({ method: 'GET' })
	);
});

it('gets an achievement by its encoded id', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(achievement));
	await expect(getAchievement('a/b?c', { fetchFn })).resolves.toEqual(achievement);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/achievements/a%2Fb%3Fc',
		expect.objectContaining({ method: 'GET' })
	);
});

it('creates an achievement', async () => {
	const fetchFn = vi
		.fn<typeof fetch>()
		.mockResolvedValue(Response.json(achievement, { status: 201 }));
	const input = { title: 'Won a contest', evidence: achievement.evidence, inCv: true };
	await expect(createAchievement(input, { fetchFn })).resolves.toEqual(achievement);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/achievements',
		expect.objectContaining({
			method: 'POST',
			headers: { 'Content-Type': 'application/json', 'X-Client-Id': clientId },
			body: JSON.stringify(input)
		})
	);
});

it('patches only the fields supplied, including explicit clears', async () => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json(achievement));
	const patch = { areaId: null, linkedinPostedOn: null, archived: false };
	await expect(patchAchievement('example', patch, { fetchFn })).resolves.toEqual(achievement);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/achievements/example',
		expect.objectContaining({ method: 'PATCH', body: JSON.stringify(patch) })
	);
});

it('reports a refused achievement with its code', async () => {
	const fetchFn = vi
		.fn<typeof fetch>()
		.mockResolvedValue(Response.json({ error: 'date_in_future' }, { status: 422 }));
	await expect(
		createAchievement({ title: 'Later', date: '2999-01-01' }, { fetchFn })
	).rejects.toMatchObject({ kind: 'http', status: 422, code: 'date_in_future' });
});
