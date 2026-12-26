import { pathSegment, request, type ApiOptions } from './client';

/** Connecting asks the service about the token, which can take ten seconds. */
const CONNECT_TIMEOUT_MS = 20_000;

export type Integration = {
	provider: string;
	status: 'connected' | 'disconnected' | 'needs_reconnect';
	/** Why the status is needs_reconnect, otherwise null. */
	reason:
		| 'token_unreadable'
		| 'token_refused'
		| 'missing_permission'
		| 'service_blocked'
		/* The rest is only for Obsidian. */
		| 'repository_public'
		| 'repository_not_found'
		| 'folder_taken'
		| 'folder_too_large'
		| 'branch_refused'
		| null;
	/** The name of the user at the service, or for Obsidian the repository. Always null for WakaTime. */
	account: string | null;
	scopes: string[];
	connectedAt: string;
	disconnectedAt: string | null;
	/** Null until the first job has run. */
	lastSyncedAt: string | null;
};

export type GitHubRepo = {
	id: string;
	/** With its owner, such as octocat/hello-world. */
	name: string;
	description: string;
	language: string | null;
	url: string;
	private: boolean;
	fork: boolean;
	pushedAt: string | null;
	portfolioCandidate: boolean;
	/** Until the user chooses, this is true for public repositories that are not forks. */
	inTimeline: boolean;
	/** The token may not read the commits. */
	commitsRefused: boolean;
	/** Since when GitHub no longer lists the repository. */
	missingSince: string | null;
};

export type GitHubRepoPatch = { portfolioCandidate?: boolean; inTimeline?: boolean };

export type CodingTime = {
	from: string;
	to: string;
	totalSeconds: number;
	/** Only days with coding time, in order. */
	days: { date: string; seconds: number }[];
	/** The longest first. */
	projects: { name: string; seconds: number }[];
};

export function listIntegrations(options?: ApiOptions) {
	// available says whether the server can store a new token at all.
	return request<{ integrations: Integration[]; available: boolean }>('/integrations', options);
}

export function disconnectIntegration(provider: string, options?: ApiOptions) {
	return request<void>(`/integrations/${pathSegment(provider)}/disconnect`, {
		...options,
		method: 'POST'
	});
}

/** Takes a fine-grained personal access token that may read metadata and contents. */
export function connectGitHub(token: string, options?: ApiOptions) {
	return request<Integration>('/integrations/github/connect', {
		...options,
		method: 'POST',
		body: { token },
		timeoutMs: CONNECT_TIMEOUT_MS
	});
}

export function listGitHubRepos(options?: ApiOptions) {
	return request<{ repos: GitHubRepo[] }>('/integrations/github/repos', options);
}

/** Leaving a repository out of the timeline also hides its earlier commits. */
export function patchGitHubRepo(id: string, body: GitHubRepoPatch, options?: ApiOptions) {
	return request<GitHubRepo>(`/integrations/github/repos/${pathSegment(id)}`, {
		...options,
		method: 'PATCH',
		body
	});
}

/** Takes an access token from https://wakatime.com/oauth. An API key is refused. */
export function connectWakaTime(token: string, options?: ApiOptions) {
	return request<Integration>('/integrations/wakatime/connect', {
		...options,
		method: 'POST',
		body: { token },
		timeoutMs: CONNECT_TIMEOUT_MS
	});
}

/** Both dates are included, at most 366 days in all. */
export function getCodingTime(range: { from: string; to: string }, options?: ApiOptions) {
	return request<CodingTime>('/integrations/wakatime/coding-time', { ...options, query: range });
}

/** Connecting also runs the first sync, which works for up to 20 seconds. */
const SYNC_TIMEOUT_MS = 60_000;

export type ObsidianPart =
	'goals' | 'notes' | 'dailyLog' | 'mood' | 'reviews' | 'achievements' | 'vision' | 'calendar';

export type ObsidianSettings = {
	/** With its owner. Empty before the first connection. */
	repository: string;
	folder: string;
	parts: ObsidianPart[];
};

/**
 * Takes a fine-grained token for one private repository that may write contents. A first sync
 * that fails still connects, so look at the reason of the answer.
 */
export function connectObsidian(
	body: { token: string; repository: string; folder?: string; parts?: ObsidianPart[] },
	options?: ApiOptions
) {
	return request<Integration>('/integrations/obsidian/connect', {
		...options,
		method: 'POST',
		body,
		timeoutMs: SYNC_TIMEOUT_MS
	});
}

export function getObsidianSettings(options?: ApiOptions) {
	return request<ObsidianSettings>('/integrations/obsidian/settings', options);
}

/** A part that is switched off leaves the folder at the next sync, but stays in the Git history. */
export function patchObsidianSettings(
	body: { folder?: string; parts?: ObsidianPart[] },
	options?: ApiOptions
) {
	return request<ObsidianSettings>('/integrations/obsidian/settings', {
		...options,
		method: 'PATCH',
		body
	});
}

/** A sync that did not finish leaves lastSyncedAt as it was. */
export function syncObsidian(options?: ApiOptions) {
	return request<Integration>('/integrations/obsidian/sync', {
		...options,
		method: 'POST',
		timeoutMs: SYNC_TIMEOUT_MS
	});
}
