import { describe, expect, it } from 'vitest';
import { ringArcs } from './ring';

const tones = (...input: Parameters<typeof ringArcs>) => ringArcs(...input).map(({ tone }) => tone);

describe('ringArcs', () => {
	it('is one arc with the progress when there are no milestones', () => {
		expect(ringArcs(25)).toEqual([
			{ from: 0, to: 1, tone: 'track' },
			{ from: 0, to: 0.25, tone: 'done' }
		]);
	});

	it('shows only the track without progress', () => {
		expect(tones(null)).toEqual(['track']);
		expect(tones(0)).toEqual(['track']);
	});

	it('never goes around more than once', () => {
		expect(ringArcs(140)[1].to).toBe(1);
	});

	it('marks only the first unfinished milestone as current', () => {
		expect(
			tones(50, [{ done: true }, { done: false, progress: 50 }, { done: false, progress: 50 }])
		).toEqual(['done', 'track', 'current', 'track']);
	});

	it('leaves room between the milestones and keeps each inside its own part', () => {
		const segments = Array.from({ length: 40 }, () => ({ done: true }));
		const arcs = ringArcs(100, segments);
		expect(arcs).toHaveLength(40);
		for (const [index, { from, to }] of arcs.entries()) {
			expect(to).toBeGreaterThan(from);
			expect(from).toBeGreaterThan(index / 40);
			expect(to).toBeLessThan((index + 1) / 40);
		}
	});
});
