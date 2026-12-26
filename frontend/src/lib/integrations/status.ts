import { ApiError } from '#lib/api/client.js';
import type { GitHubRepo, Integration } from '#lib/api/integrations.js';
import { errorText } from '#lib/errors.js';
import { m } from '#lib/paraglide/messages.js';

export type Provider = 'github' | 'wakatime';

export const serviceNames: Record<Provider, string> = { github: 'GitHub', wakatime: 'WakaTime' };

export function stateOf(item: Integration | undefined) {
	return !item || item.status === 'disconnected' ? 'off' : item.status;
}

/** A first sync can take a while, so only after an hour is the scheduler worth a word. */
export function neverSynced(item: Integration, now: number) {
	return (
		item.status === 'connected' &&
		!item.lastSyncedAt &&
		now - Date.parse(item.connectedAt) > 3_600_000
	);
}

export function reasonText(provider: Provider, reason: NonNullable<Integration['reason']>) {
	const service = serviceNames[provider];
	return {
		token_unreadable: () => m.integration_reason_unreadable(),
		token_refused: () => m.integration_reason_refused(),
		missing_permission: () =>
			provider === 'github'
				? m.integration_github_reason_permission()
				: m.integration_wakatime_reason_permission(),
		service_blocked: () => m.integration_reason_blocked({ service }),
		repository_public: () => m.obsidian_reason_public(),
		repository_not_found: () => m.obsidian_reason_not_found(),
		folder_taken: () => m.obsidian_reason_folder_taken(),
		folder_too_large: () => m.obsidian_reason_folder_large(),
		branch_refused: () => m.obsidian_reason_branch()
	}[reason]();
}

export function notSetUp(error: unknown) {
	return error instanceof ApiError && error.code === 'integrations_unavailable';
}

/** What went wrong while connecting. */
export function connectText(provider: Provider, error: unknown) {
	const service = serviceNames[provider];
	const byCode: Record<string, () => string> = {
		invalid_token: () =>
			provider === 'github'
				? m.integration_error_github_token()
				: m.integration_error_wakatime_token(),
		classic_token: () => m.integration_error_classic(),
		api_key_not_supported: () => m.integration_error_api_key(),
		token_refused: () => m.integration_error_refused({ service }),
		missing_permission: () => m.integration_error_permission(),
		service_unavailable: () => m.integration_error_unavailable({ service }),
		integrations_unavailable: () => m.integration_not_set_up()
	};
	const known = error instanceof ApiError ? byCode[error.code ?? ''] : undefined;
	return known ? known() : errorText(error);
}

/** Why a repository that the user never turned on is out of the timeline. */
export function whyOff(repo: GitHubRepo) {
	if (repo.inTimeline) return null;
	return repo.private ? 'private' : repo.fork ? 'fork' : null;
}

export function findRepos(repos: GitHubRepo[], query: string) {
	const wanted = query.trim().toLowerCase();
	if (!wanted) return repos;
	return repos.filter((repo) =>
		[repo.name, repo.description, repo.language ?? ''].some((text) =>
			text.toLowerCase().includes(wanted)
		)
	);
}
