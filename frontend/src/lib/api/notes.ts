import { pathSegment, request, type ApiOptions } from './client';

type JsonValue = string | number | boolean | null | JsonValue[] | JsonObject;
type JsonObject = { [key: string]: JsonValue };

export type CreateNoteInput = { title: string; body?: string; frontmatter?: JsonObject };
export type PatchNoteInput = Partial<CreateNoteInput> & {
	archived?: boolean;
	expectedUpdatedAt?: string;
};

export type Note = Required<CreateNoteInput> & {
	id: string;
	createdAt: string;
	updatedAt: string;
	archivedAt: string | null;
};

export type NoteSummary = Pick<Note, 'id' | 'title' | 'updatedAt' | 'archivedAt'> & {
	excerpt: string;
};
export type NotePage = { notes: NoteSummary[]; nextCursor: string | null };
export type NoteFilters = { archived?: boolean; q?: string; limit?: number; cursor?: string };

export function listNotes(query: NoteFilters = {}, options?: ApiOptions) {
	return request<NotePage>('/notes', { ...options, query });
}

export async function getNote(id: string, options?: ApiOptions) {
	return request<Note>(`/notes/${pathSegment(id)}`, options);
}

export function createNote(body: CreateNoteInput, options?: ApiOptions) {
	return request<Note>('/notes', { ...options, method: 'POST', body });
}

export async function patchNote(id: string, body: PatchNoteInput, options?: ApiOptions) {
	return request<Note>(`/notes/${pathSegment(id)}`, { ...options, method: 'PATCH', body });
}
