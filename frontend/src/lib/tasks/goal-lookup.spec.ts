import { beforeEach, expect, it, vi } from 'vitest';
import type { Task } from '#lib/api/tasks.js';
import { GoalLookup } from './goal-lookup.svelte';

const api = vi.hoisted(() => ({ listGoals: vi.fn(), getGoal: vi.fn() }));
vi.mock('#lib/api/goals.js', () => api);

const { signal } = new AbortController();
const linked = { milestoneId: 'ms', areaId: null } as Task;
const goal = (areaId: string) => ({ id: 'g', areaId, milestones: [{ id: 'ms' }] });

beforeEach(() => {
	api.listGoals.mockReset().mockResolvedValue({ goals: [{ id: 'g' }] });
	api.getGoal.mockReset().mockResolvedValue(goal('work'));
});

it('asks nothing when no task belongs to a milestone', async () => {
	await new GoalLookup().load([{ milestoneId: null } as Task], signal);
	expect(api.listGoals).not.toHaveBeenCalled();
});

it('knows until when the goal of a task is unknown', async () => {
	const lookup = new GoalLookup();
	expect(lookup.isLoading(linked)).toBe(true);
	await lookup.load([linked], signal);
	expect([lookup.isLoading(linked), lookup.areaIdOf(linked)]).toEqual([false, 'work']);
});

it('follows a goal that moved to another area', async () => {
	const lookup = new GoalLookup();
	await lookup.load([linked], signal);
	api.getGoal.mockResolvedValue(goal('home'));
	await lookup.load([linked], signal);
	expect(lookup.areaIdOf(linked)).toBe('home');
});

it('keeps what it knew when loading fails, and does not wait forever', async () => {
	const lookup = new GoalLookup();
	await lookup.load([linked], signal);
	api.listGoals.mockRejectedValue(new Error('down'));
	await lookup.load([linked], signal);
	expect(lookup.areaIdOf(linked)).toBe('work');
	const other = new GoalLookup();
	await other.load([linked], signal);
	expect(other.isLoading(linked)).toBe(false);
});
