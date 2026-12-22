import { pathSegment, request, type ApiOptions } from './client';
import type { CreateGoalInput, GoalStatus } from './goals';

export type Affirmation = {
	id: string;
	content: string;
	createdAt: string;
	updatedAt: string;
	archivedAt: string | null;
};

export type AffirmationInput = { content: string };
export type PatchAffirmationInput = Partial<AffirmationInput> & { archived?: boolean };

/** The affirmation is null while the user has none. */
export type DailyAffirmation = { date: string; affirmation: Affirmation | null };

export type CreateVisionItemInput = {
	title: string;
	/** Markdown. */
	description?: string;
	areaId?: string | null;
	/** Starts with http:// or https://. It is on another server, which sees who loads it. */
	imageUrl?: string | null;
};

export type PatchVisionItemInput = Partial<CreateVisionItemInput> & { archived?: boolean };

export type VisionItem = Required<CreateVisionItemInput> & {
	id: string;
	position: number;
	createdAt: string;
	updatedAt: string;
	archivedAt: string | null;
};

export type VisionFilters = { areaId?: string; archived?: boolean };

type WishFields = {
	title: string;
	/** Markdown. */
	description?: string;
	/** Starts with http:// or https://. */
	url?: string | null;
	/** At most two decimals, without a currency. */
	estimatedPrice?: number | null;
};

export type CreateWishInput = WishFields & {
	/** The item is locked until this goal is completed. */
	rewardGoalId?: string | null;
};

/** An item cannot be marked fulfilled while it is locked. */
export type PatchWishInput = Partial<CreateWishInput> & {
	fulfilled?: boolean;
	archived?: boolean;
};

export type LinkedGoal = {
	id: string;
	title: string;
	status: GoalStatus;
	archivedAt: string | null;
};

export type Wish = Required<WishFields> & {
	id: string;
	rewardGoal: LinkedGoal | null;
	/** Computed from the reward goal. It turns true again when that goal is reopened. */
	locked: boolean;
	/** The goal that this item became. */
	promotedGoal: LinkedGoal | null;
	fulfilledAt: string | null;
	createdAt: string;
	updatedAt: string;
	archivedAt: string | null;
};

export type WishFilters = { fulfilled?: boolean; archived?: boolean };

/**
 * The title and description default to those of the item, and the target value of
 * a target goal to its estimated price.
 */
export type PromoteWishInput = Pick<
	CreateGoalInput,
	'areaId' | 'startDate' | 'endDate' | 'progressType'
> &
	Partial<Pick<CreateGoalInput, 'title' | 'description' | 'targetValue' | 'unit'>>;

export function listAffirmations(query: { archived?: boolean } = {}, options?: ApiOptions) {
	return request<{ affirmations: Affirmation[] }>('/affirmations', { ...options, query });
}

/** Stays the same during the user's day, which starts at 03:00. */
export function getTodaysAffirmation(options?: ApiOptions) {
	return request<DailyAffirmation>('/affirmations/today', options);
}

export async function getAffirmation(id: string, options?: ApiOptions) {
	return request<Affirmation>(`/affirmations/${pathSegment(id)}`, options);
}

export function createAffirmation(body: AffirmationInput, options?: ApiOptions) {
	return request<Affirmation>('/affirmations', { ...options, method: 'POST', body });
}

export async function patchAffirmation(
	id: string,
	body: PatchAffirmationInput,
	options?: ApiOptions
) {
	return request<Affirmation>(`/affirmations/${pathSegment(id)}`, {
		...options,
		method: 'PATCH',
		body
	});
}

export function listVisionItems(query: VisionFilters = {}, options?: ApiOptions) {
	return request<{ items: VisionItem[] }>('/vision-items', { ...options, query });
}

export async function getVisionItem(id: string, options?: ApiOptions) {
	return request<VisionItem>(`/vision-items/${pathSegment(id)}`, options);
}

export function createVisionItem(body: CreateVisionItemInput, options?: ApiOptions) {
	return request<VisionItem>('/vision-items', { ...options, method: 'POST', body });
}

export async function patchVisionItem(
	id: string,
	body: PatchVisionItemInput,
	options?: ApiOptions
) {
	return request<VisionItem>(`/vision-items/${pathSegment(id)}`, {
		...options,
		method: 'PATCH',
		body
	});
}

/** Takes the IDs of all items that are not archived, in the new order. */
export function reorderVisionItems(ids: readonly string[], options?: ApiOptions) {
	return request<void>('/vision-items/order', { ...options, method: 'PUT', body: { ids } });
}

export function listWishlist(query: WishFilters = {}, options?: ApiOptions) {
	return request<{ items: Wish[] }>('/wishlist', { ...options, query });
}

export async function getWish(id: string, options?: ApiOptions) {
	return request<Wish>(`/wishlist/${pathSegment(id)}`, options);
}

export function createWish(body: CreateWishInput, options?: ApiOptions) {
	return request<Wish>('/wishlist', { ...options, method: 'POST', body });
}

export async function patchWish(id: string, body: PatchWishInput, options?: ApiOptions) {
	return request<Wish>(`/wishlist/${pathSegment(id)}`, { ...options, method: 'PATCH', body });
}

/** Creates a goal from the item. This works once per item. */
export async function promoteWish(id: string, body: PromoteWishInput, options?: ApiOptions) {
	return request<Wish>(`/wishlist/${pathSegment(id)}/promote`, {
		...options,
		method: 'POST',
		body
	});
}
