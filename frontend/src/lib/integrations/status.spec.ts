import { describe, expect, it } from 'vitest';
import { ApiError } from '#lib/api/client.js';
import type { GitHubRepo, Integration } from '#lib/api/integrations.js';
import { m } from '#lib/paraglide/messages.js';
import {
	connectText,
	findRepos,
	neverSynced,
	needsNewConnection,
	notSetUp,
	sendOutcome,
	reasonText,
	stateOf,
	whyOff
} from './status';

const item: Integration = {
	provider: 'github',
	status: 'connected',
	reason: null,
	account: 'octocat',
	scopes: [],
	connectedAt: '2027-01-01T00:00:00Z',
	disconnectedAt: null,
	lastSyncedAt: null
};

const repo: GitHubRepo = {
	id: '1',
	name: 'octocat/Hello',
	description: 'A greeting',
	language: null,
	url: 'https://github.com/octocat/Hello',
	private: false,
	fork: false,
	pushedAt: null,
	portfolioCandidate: false,
	inTimeline: true,
	commitsRefused: false,
	missingSince: null
};

const refused = (code: string, status = 422) => new ApiError('http', status, code);

describe('stateOf', () => {
	it('treats no connection and a removed one alike', () => {
		expect(stateOf(undefined)).toBe('off');
		expect(stateOf({ ...item, status: 'disconnected' })).toBe('off');
		expect(stateOf(item)).toBe('connected');
		expect(stateOf({ ...item, status: 'needs_reconnect' })).toBe('needs_reconnect');
	});
});

describe('neverSynced', () => {
	const at = (time: string) => Date.parse(time);
	it('waits an hour before it blames the scheduler', () => {
		expect(neverSynced(item, at('2027-01-01T00:59:00Z'))).toBe(false);
		expect(neverSynced(item, at('2027-01-01T01:01:00Z'))).toBe(true);
	});
	it('says nothing after a sync or when the token is the trouble', () => {
		const later = at('2027-01-02T00:00:00Z');
		expect(neverSynced({ ...item, lastSyncedAt: item.connectedAt }, later)).toBe(false);
		expect(neverSynced({ ...item, status: 'needs_reconnect' }, later)).toBe(false);
	});
});

describe('texts', () => {
	it('has a message of its own for every code of the API', () => {
		const codes = [
			'invalid_token',
			'classic_token',
			'api_key_not_supported',
			'token_refused',
			'missing_permission',
			'service_unavailable',
			'integrations_unavailable'
		];
		for (const provider of ['github', 'wakatime'] as const) {
			const texts = codes.map((code) => connectText(provider, refused(code)));
			expect(new Set(texts).size).toBe(codes.length);
			expect(texts).not.toContain(m.error_refused());
			expect(texts).not.toContain(m.error_unknown());
		}
		expect(connectText('github', new ApiError('network'))).toBe(m.error_network());
	});
	it('says why a connection needs the user', () => {
		const reasons = [
			'token_unreadable',
			'token_refused',
			'missing_permission',
			'service_blocked'
		] as const;
		const texts = reasons.map((reason) => reasonText('github', reason));
		expect(new Set(texts).size).toBe(reasons.length);
		expect(reasonText('wakatime', 'missing_permission')).not.toBe(texts[2]);
	});
	it('knows a server without a key', () => {
		expect(notSetUp(refused('integrations_unavailable', 503))).toBe(true);
		expect(notSetUp(refused('service_unavailable', 503))).toBe(false);
		expect(notSetUp(undefined)).toBe(false);
	});
});

describe('repositories', () => {
	it('says why one is off at first', () => {
		expect(whyOff(repo)).toBe(null);
		expect(whyOff({ ...repo, private: true })).toBe(null);
		expect(whyOff({ ...repo, private: true, inTimeline: false })).toBe('private');
		expect(whyOff({ ...repo, fork: true, inTimeline: false })).toBe('fork');
		expect(whyOff({ ...repo, inTimeline: false })).toBe(null);
	});
	it('finds by name, description and language', () => {
		const other = { ...repo, id: '2', name: 'octocat/api', description: '', language: 'Go' };
		const all = [repo, other];
		expect(findRepos(all, '  ')).toEqual(all);
		expect(findRepos(all, 'HELLO')).toEqual([repo]);
		expect(findRepos(all, 'greet')).toEqual([repo]);
		expect(findRepos(all, 'go')).toEqual([other]);
	});
});

describe('obsidian', () => {
	it('has a message of its own for every code of the API', () => {
		const codes = [
			'invalid_token',
			'classic_token',
			'invalid_repository',
			'invalid_folder',
			'invalid_parts',
			'token_refused',
			'missing_permission',
			'repository_public',
			'repository_not_found',
			'folder_taken',
			'folder_too_large',
			'branch_refused',
			'sync_in_progress',
			'service_unavailable',
			'integrations_unavailable'
		];
		const texts = codes.map((code) => connectText('obsidian', refused(code)));
		expect(new Set(texts).size).toBe(codes.length);
		expect(texts).not.toContain(m.error_refused());
		expect(texts).not.toContain(m.error_unknown());
		expect(reasonText('obsidian', 'missing_permission')).not.toBe(
			reasonText('wakatime', 'missing_permission')
		);
	});
	it('asks for a token only when a new one can help', () => {
		for (const reason of ['token_refused', 'missing_permission', 'repository_not_found'] as const) {
			expect(needsNewConnection('obsidian', reason)).toBe(true);
		}
		for (const reason of ['folder_taken', 'repository_public', 'branch_refused'] as const) {
			expect(needsNewConnection('obsidian', reason)).toBe(false);
		}
		expect(needsNewConnection('github', 'service_blocked')).toBe(true);
	});
	it('says how a send went, although the answer was 200', () => {
		const sent = { ...item, lastSyncedAt: '2027-01-01T01:00:00Z' };
		expect(sendOutcome(null, sent)).toBe('sent');
		expect(sendOutcome(sent.lastSyncedAt, sent)).toBe('unfinished');
		expect(sendOutcome(null, { ...item, reason: 'folder_taken' })).toBe('stopped');
	});
});
