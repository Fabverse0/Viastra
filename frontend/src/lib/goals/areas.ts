import { listAreas, type Area } from '#lib/api/areas.js';
import type { ApiOptions } from '#lib/api/client.js';
import type { Goal } from '#lib/api/goals.js';

/** Joins the two lists of the API. An area archived between the requests is in both. */
export function mergeAreas(active: Area[], archived: Area[]): Area[] {
	const known = new Set(active.map(({ id }) => id));
	return [...active, ...archived.filter(({ id }) => !known.has(id))];
}

/** Every area, because a finished goal can belong to one in the archive. */
export async function listAllAreas(options?: ApiOptions): Promise<Area[]> {
	const [active, archived] = await Promise.all([
		listAreas({}, options),
		listAreas({ archived: true }, options)
	]);
	return mergeAreas(active.areas, archived.areas);
}

/** The areas in use, and the one that the goal already has even when it is in the archive. */
export function choosableAreas(areas: Area[], currentId: string): Area[] {
	return areas.filter(({ id, archivedAt }) => archivedAt === null || id === currentId);
}

/** Leaves out areas without goals. Goals of an area that is not in the list come last. */
export function groupByArea(goals: Goal[], areas: Area[]): { area?: Area; goals: Goal[] }[] {
	const known = new Set(areas.map(({ id }) => id));
	return [
		...areas.map((area) => ({ area, goals: goals.filter(({ areaId }) => areaId === area.id) })),
		{ area: undefined, goals: goals.filter(({ areaId }) => !known.has(areaId)) }
	].filter((group) => group.goals.length > 0);
}
