import type { PlaceRoute } from './places';

/** Pages that belong to a place without being below its address. */
const alsoBelow: Partial<Record<PlaceRoute, string[]>> = {
	'/(app)': ['/(app)/log'],
	'/(app)/timeline': ['/(app)/reviews', '/(app)/achievements'],
	'/(app)/goals': ['/(app)/vision']
};

/** The value of aria-current: the page itself, or a page that belongs to it. */
export function currentState(
	place: PlaceRoute,
	routeId: string | null | undefined
): 'page' | 'true' | undefined {
	if (!routeId) return undefined;
	if (routeId === place) return 'page';
	// Home is the start of every address, so only the pages named above belong to it.
	const parents = [...(place === '/(app)' ? [] : [place]), ...(alsoBelow[place] ?? [])];
	const inside = parents.some((parent) => routeId === parent || routeId.startsWith(`${parent}/`));
	return inside ? 'true' : undefined;
}
