import type { AchievementFilters } from '#lib/api/achievements.js';

/** What the list shows. The middle three are what the monthly review works through. */
const queries = {
	all: {},
	'no-cv': { inCv: false },
	'no-portfolio': { inPortfolio: false },
	'not-posted': { posted: false },
	archived: { archived: true }
} satisfies Record<string, AchievementFilters>;
export type AchievementView = keyof typeof queries;

/** An empty year or area means all of them. */
export type ListFilters = { year: string; area: string; view: AchievementView };
export const noFilters: ListFilters = { year: '', area: '', view: 'all' };

export function readFilters(params: Pick<URLSearchParams, 'get'>): ListFilters {
	const year = params.get('year') ?? '';
	const area = params.get('area') ?? '';
	const view = params.get('view') ?? '';
	return {
		year: /^[1-9]\d{3}$/.test(year) ? year : '',
		area: /^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/i.test(area) ? area : '',
		view: Object.hasOwn(queries, view) ? (view as AchievementView) : 'all'
	};
}

export function filterSearch({ year, area, view }: ListFilters): string {
	const params = new URLSearchParams({
		...(year && { year }),
		...(area && { area }),
		...(view !== 'all' && { view })
	});
	return params.size ? `?${params}` : '';
}

export function filterQuery({ year, area, view }: ListFilters): AchievementFilters {
	return {
		...(year && { year: Number(year) }),
		...(area && { areaId: area }),
		...queries[view]
	};
}

/** The server does not tell which years have something. `known` holds years that were seen. */
export function yearOptions(current: string, known: string[]): string[] {
	const recent = Array.from({ length: 10 }, (_, back) => String(Number(current) - back));
	return [...new Set([...recent, ...known.filter(Boolean)])].sort().reverse();
}
