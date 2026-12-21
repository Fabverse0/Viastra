import { pathSegment, request, type ApiOptions } from './client';

export type AreaColor =
	'gray' | 'red' | 'orange' | 'yellow' | 'green' | 'teal' | 'blue' | 'purple' | 'pink';
export type AreaIcon =
	| 'graduation-cap'
	| 'briefcase'
	| 'heart-pulse'
	| 'wallet'
	| 'users'
	| 'palette'
	| 'handshake'
	| 'circle';

export type CreateAreaInput = {
	name: string;
	color: AreaColor;
	icon: AreaIcon;
};

export type PatchAreaInput = Partial<CreateAreaInput> & { archived?: boolean };
export type Area = CreateAreaInput & { id: string; archivedAt: string | null };
export type AreaList = { areas: Area[] };
export type AreaFilters = { archived?: boolean };

export function listAreas(query: AreaFilters = {}, options?: ApiOptions) {
	return request<AreaList>('/areas', { ...options, query });
}

export function createArea(body: CreateAreaInput, options?: ApiOptions) {
	return request<Area>('/areas', { ...options, method: 'POST', body });
}

export async function patchArea(id: string, body: PatchAreaInput, options?: ApiOptions) {
	return request<Area>(`/areas/${pathSegment(id)}`, { ...options, method: 'PATCH', body });
}

export function reorderAreas(ids: readonly string[], options?: ApiOptions) {
	return request<void>('/areas/order', { ...options, method: 'PUT', body: { ids } });
}
