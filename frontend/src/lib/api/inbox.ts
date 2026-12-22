import { pathSegment, request, type ApiOptions } from './client';

export type InboxResultType = 'task' | 'note' | 'achievement' | 'wishlist_item';

export type InboxItem = {
	id: string;
	content: string;
	source: 'app' | 'telegram' | 'mcp';
	resultType: InboxResultType | null;
	resultId: string | null;
	processedAt: string | null;
	createdAt: string;
	updatedAt: string;
	archivedAt: string | null;
};

export type InboxPage = { items: InboxItem[]; nextCursor: string | null };

export type InboxFilters = {
	status?: 'pending' | 'processed' | 'archived';
	limit?: number;
	cursor?: string;
};

export type CreateInboxItemInput = { content: string };
export type PatchInboxItemInput = { content?: string; archived?: boolean };
export type ProcessInboxItemInput = { type: InboxResultType; title: string; content?: string };

export function listInbox(query: InboxFilters = {}, options?: ApiOptions) {
	return request<InboxPage>('/inbox', { ...options, query });
}

export function createInboxItem(body: CreateInboxItemInput, options?: ApiOptions) {
	return request<InboxItem>('/inbox', { ...options, method: 'POST', body });
}

export async function patchInboxItem(id: string, body: PatchInboxItemInput, options?: ApiOptions) {
	return request<InboxItem>(`/inbox/${pathSegment(id)}`, { ...options, method: 'PATCH', body });
}

export async function processInboxItem(
	id: string,
	body: ProcessInboxItemInput,
	options?: ApiOptions
) {
	return request<InboxItem>(`/inbox/${pathSegment(id)}/process`, {
		...options,
		method: 'POST',
		body
	});
}
