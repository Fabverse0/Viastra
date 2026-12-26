import { expect, it, vi } from 'vitest';
import {
	connectGitHub,
	connectWakaTime,
	disconnectIntegration,
	getCodingTime,
	listGitHubRepos,
	listIntegrations,
	patchGitHubRepo
} from './integrations';

it.each([
	['GET', '/api/integrations', undefined, listIntegrations],
	[
		'POST',
		'/api/integrations/github/disconnect',
		undefined,
		(options: object) => disconnectIntegration('github', options)
	],
	[
		'POST',
		'/api/integrations/github/connect',
		{ token: 'made up' },
		(options: object) => connectGitHub('made up', options)
	],
	['GET', '/api/integrations/github/repos', undefined, listGitHubRepos],
	[
		'PATCH',
		'/api/integrations/github/repos/a%2Fb',
		{ inTimeline: false },
		(options: object) => patchGitHubRepo('a/b', { inTimeline: false }, options)
	],
	[
		'POST',
		'/api/integrations/wakatime/connect',
		{ token: 'made up' },
		(options: object) => connectWakaTime('made up', options)
	],
	[
		'GET',
		'/api/integrations/wakatime/coding-time?from=2027-01-01&to=2027-01-07',
		undefined,
		(options: object) => getCodingTime({ from: '2027-01-01', to: '2027-01-07' }, options)
	]
])('%s %s', async (method, url, body, call) => {
	const fetchFn = vi.fn<typeof fetch>().mockResolvedValue(Response.json({}));
	await call({ fetchFn });
	expect(fetchFn).toHaveBeenCalledOnce();
	const [calledUrl, init] = fetchFn.mock.calls[0];
	expect(calledUrl).toBe(url);
	expect(init?.method).toBe(method);
	expect(init?.body ? JSON.parse(init.body as string) : undefined).toEqual(body);
});
