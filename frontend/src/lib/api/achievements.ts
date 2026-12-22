import { pathSegment, request, type ApiOptions } from './client';

export type AchievementSource = 'auto' | 'manual';
/** The URL always starts with http:// or https://. */
export type EvidenceLink = { label: string; url: string };

export type CreateAchievementInput = {
	title: string;
	/** Markdown. */
	description?: string;
	/** Today when omitted. It cannot be in the future. */
	date?: string;
	areaId?: string | null;
	/** Replaces the whole list. At most 10 links. */
	evidence?: EvidenceLink[];
	inCv?: boolean;
	inPortfolio?: boolean;
	linkedinPostedOn?: string | null;
};

export type PatchAchievementInput = Partial<CreateAchievementInput> & { archived?: boolean };

/** An automatic achievement always has a goal, and a milestone if it came from one. */
type Origin =
	| { source: 'auto'; goalId: string; milestoneId: string | null }
	| { source: 'manual'; goalId: null; milestoneId: null };

export type Achievement = Required<CreateAchievementInput> &
	Origin & {
		id: string;
		createdAt: string;
		updatedAt: string;
		archivedAt: string | null;
	};

export type AchievementPage = { achievements: Achievement[]; nextCursor: string | null };
export type AchievementFilters = {
	year?: number;
	areaId?: string;
	source?: AchievementSource;
	inCv?: boolean;
	inPortfolio?: boolean;
	/** Whether it was posted to LinkedIn. */
	posted?: boolean;
	archived?: boolean;
	limit?: number;
	cursor?: string;
};

export function listAchievements(query: AchievementFilters = {}, options?: ApiOptions) {
	return request<AchievementPage>('/achievements', { ...options, query });
}

export async function getAchievement(id: string, options?: ApiOptions) {
	return request<Achievement>(`/achievements/${pathSegment(id)}`, options);
}

export function createAchievement(body: CreateAchievementInput, options?: ApiOptions) {
	return request<Achievement>('/achievements', { ...options, method: 'POST', body });
}

export async function patchAchievement(
	id: string,
	body: PatchAchievementInput,
	options?: ApiOptions
) {
	return request<Achievement>(`/achievements/${pathSegment(id)}`, {
		...options,
		method: 'PATCH',
		body
	});
}
