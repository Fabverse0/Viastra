import { pathSegment, request, type ApiOptions } from './client';

/**
 * What a token can open. `goals` includes milestones, and `daily_log` is the note and the
 * gratitude of a day without the mood.
 */
export const aiKinds = [
	'goals',
	'tasks',
	'notes',
	'timeline',
	'daily_log',
	'mood',
	'reviews',
	'achievements'
] as const;
export type AiKind = (typeof aiKinds)[number];

export type AiAccessInput = {
	/** One line of at most 100 characters. */
	name: string;
	/** Closed unless listed. */
	kinds?: AiKind[];
	/** Closed unless listed, for goals, tasks and achievements. */
	areaIds?: string[];
	/** Opens tasks and achievements that belong to no area. */
	withoutArea?: boolean;
	mayPropose?: boolean;
};
/** expiresInDays is 1 to 90, and cannot be changed later. */
export type CreateAiTokenInput = AiAccessInput & { expiresInDays: number };

export type AiToken = Required<AiAccessInput> & {
	id: string;
	status: 'active' | 'expired' | 'revoked';
	createdAt: string;
	expiresAt: string;
	lastUsedAt: string | null;
	revokedAt: string | null;
};
/** The secret is what the AI program sends. It cannot be read again. */
export type CreatedAiToken = { token: AiToken; secret: string };

export type AiProposalStatus = 'pending' | 'accepted' | 'rejected' | 'undone';
/** Exactly what accepting it stores. Show title and content as plain text and in full. */
export type AiProposal = {
	id: string;
	type: 'task' | 'note' | 'achievement';
	title: string;
	/** The notes of a task, the body of a note or the description of an achievement. */
	content: string;
	areaId: string | null;
	areaName: string | null;
	/** When a task is due, or the day of an achievement. */
	date: string | null;
	status: AiProposalStatus;
	tokenId: string;
	tokenName: string;
	/** The task, note or achievement that accepting made. */
	resultId: string | null;
	createdAt: string;
	decidedAt: string | null;
	undoneAt: string | null;
};
export type AiProposalPage = { proposals: AiProposal[]; nextCursor: string | null };
export type AiProposalFilters = { status?: AiProposalStatus; limit?: number; cursor?: string };

export type AiTool =
	| 'cari_catatan'
	| 'ringkas_periode'
	| 'progres_goal'
	| 'timeline'
	| 'usul_tugas'
	| 'usul_catatan'
	| 'usul_pencapaian'
	| 'unknown';
/** One call of a tool. It never tells what was asked or answered. */
export type AiActivity = {
	id: string;
	tokenId: string;
	tokenName: string;
	tool: AiTool;
	kinds: AiKind[];
	results: number;
	/** `limited` stands for all calls over the limit within one minute. */
	outcome: 'ok' | 'refused' | 'failed' | 'limited';
	createdAt: string;
};
export type AiActivityPage = { items: AiActivity[]; nextCursor: string | null };
export type AiActivityFilters = { tokenId?: string; limit?: number; cursor?: string };

export function listAiTokens(options?: ApiOptions) {
	return request<{ tokens: AiToken[] }>('/ai/tokens', options);
}

export function createAiToken(body: CreateAiTokenInput, options?: ApiOptions) {
	return request<CreatedAiToken>('/ai/tokens', { ...options, method: 'POST', body });
}

/** A list that is sent replaces the stored one. */
export async function patchAiToken(id: string, body: Partial<AiAccessInput>, options?: ApiOptions) {
	return request<AiToken>(`/ai/tokens/${pathSegment(id)}`, { ...options, method: 'PATCH', body });
}

/** The token stops working at once and for good. */
export async function revokeAiToken(id: string, options?: ApiOptions) {
	return request<void>(`/ai/tokens/${pathSegment(id)}/revoke`, { ...options, method: 'POST' });
}

/** Lists pending proposals unless another status is asked for. */
export function listAiProposals(query: AiProposalFilters = {}, options?: ApiOptions) {
	return request<AiProposalPage>('/ai/proposals', { ...options, query });
}

export async function acceptAiProposal(id: string, options?: ApiOptions) {
	return decide(id, 'accept', options);
}

export async function rejectAiProposal(id: string, options?: ApiOptions) {
	return decide(id, 'reject', options);
}

/** Archives what accepting made, together with later edits. */
export async function undoAiProposal(id: string, options?: ApiOptions) {
	return decide(id, 'undo', options);
}

function decide(id: string, action: 'accept' | 'reject' | 'undo', options?: ApiOptions) {
	return request<AiProposal>(`/ai/proposals/${pathSegment(id)}/${action}`, {
		...options,
		method: 'POST'
	});
}

export function listAiActivity(query: AiActivityFilters = {}, options?: ApiOptions) {
	return request<AiActivityPage>('/ai/activity', { ...options, query });
}
