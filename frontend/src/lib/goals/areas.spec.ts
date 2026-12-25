import { describe, expect, it } from 'vitest';
import type { Area } from '#lib/api/areas.js';
import type { Goal } from '#lib/api/goals.js';
import { choosableAreas, groupByArea, mergeAreas } from './areas';

const area = (id: string, archivedAt: string | null = null): Area => ({
	id,
	name: id.toUpperCase(),
	color: 'gray',
	icon: 'circle',
	archivedAt
});
const goal = (id: string, areaId: string) => ({ id, areaId }) as Goal;
const old = '2027-01-01T00:00:00Z';

describe('mergeAreas', () => {
	it('lists an area once when it was archived between the two requests', () => {
		expect(mergeAreas([area('a'), area('b')], [area('b', old), area('c', old)])).toEqual([
			area('a'),
			area('b'),
			area('c', old)
		]);
	});
});

describe('choosableAreas', () => {
	const areas = [area('a'), area('b', old), area('c', old)];

	it('offers the areas in use', () => {
		expect(choosableAreas(areas, '')).toEqual([area('a')]);
	});

	it('also offers the archived area that the goal already has', () => {
		expect(choosableAreas(areas, 'c')).toEqual([area('a'), area('c', old)]);
	});
});

describe('groupByArea', () => {
	it('keeps the order of the areas and leaves out empty ones', () => {
		const goals = [goal('1', 'c'), goal('2', 'a'), goal('3', 'a')];
		const groups = groupByArea(goals, [area('a'), area('b'), area('c', old)]);
		expect(groups.map((group) => [group.area?.id, group.goals.map(({ id }) => id)])).toEqual([
			['a', ['2', '3']],
			['c', ['1']]
		]);
	});

	it('never hides a goal whose area is not known yet', () => {
		const groups = groupByArea([goal('1', 'new')], [area('a')]);
		expect(groups).toEqual([{ area: undefined, goals: [goal('1', 'new')] }]);
	});
});
