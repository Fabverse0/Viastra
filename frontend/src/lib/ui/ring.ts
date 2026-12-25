export type RingSegment = { done: boolean; /** 0 to 100. */ progress?: number | null };
export type RingArc = { from: number; to: number; tone: 'track' | 'done' | 'current' };

/** Half of a rounded line end plus some air, as a part of the circle. */
const GAP = 0.044;
/** So that a segment that has just started is still visible. */
const SMALLEST = 0.004;

const clamp = (percent: number) => Math.min(100, Math.max(0, percent)) / 100;

/**
 * Divides a circle, whose length is 1, into one arc per milestone. The first milestone that is
 * not done is the current one. Without milestones it is one arc with the progress.
 */
export function ringArcs(progress: number | null, segments: RingSegment[] = []): RingArc[] {
	if (segments.length < 2) {
		const arcs: RingArc[] = [{ from: 0, to: 1, tone: 'track' }];
		const part = clamp(progress ?? 0);
		if (part > 0) arcs.push({ from: 0, to: part, tone: 'done' });
		return arcs;
	}
	const gap = Math.min(GAP, 0.5 / segments.length);
	const current = segments.findIndex(({ done }) => !done);
	return segments.flatMap((segment, index): RingArc[] => {
		const from = index / segments.length + gap / 2;
		const to = (index + 1) / segments.length - gap / 2;
		if (segment.done) return [{ from, to, tone: 'done' }];
		const track = { from, to, tone: 'track' as const };
		const part = clamp(segment.progress ?? 0);
		if (index !== current || part === 0) return [track];
		const reached = from + Math.max(SMALLEST, (to - from) * part);
		return [track, { from, to: reached, tone: 'current' }];
	});
}
