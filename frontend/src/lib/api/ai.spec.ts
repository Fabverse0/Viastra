import { expect, it, vi } from 'vitest';
import {
	acceptAiProposal,
	createAiToken,
	listAiActivity,
	listAiProposals,
	listAiTokens,
	patchAiToken,
	rejectAiProposal,
	revokeAiToken,
	undoAiProposal,
	type AiActivityPage,
	type AiProposal,
	type AiProposalPage,
	type AiToken,
	type CreatedAiToken
} from './ai';

const timestamp = '2027-01-01T00:00:00Z';
const token: AiToken = {
	id: 'example',
	name: 'Claude Code',
	status: 'active',
	kinds: ['goals', 'daily_log'],
	areaIds: ['area'],
	withoutArea: false,
	mayPropose: true,
	createdAt: timestamp,
	expiresAt: '2027-01-31T00:00:00Z',
	lastUsedAt: null,
	revokedAt: null
};
const proposal: AiProposal = {
	id: 'example',
	type: 'task',
	title: 'Water the plants',
	content: '',
	areaId: null,
	areaName: null,
	date: '2027-05-01',
	status: 'pending',
	tokenId: 'example',
	tokenName: 'Claude Code',
	resultId: null,
	createdAt: timestamp,
	decidedAt: null,
	undoneAt: null
};

function answering(body: unknown, status = 200) {
	return vi.fn<typeof fetch>().mockImplementation(async () => Response.json(body, { status }));
}

it('lists tokens and creates one', async () => {
	const list = answering({ tokens: [token] });
	await expect(listAiTokens({ fetchFn: list })).resolves.toEqual({ tokens: [token] });
	expect(list).toHaveBeenCalledWith('/api/ai/tokens', expect.objectContaining({ method: 'GET' }));

	const created: CreatedAiToken = { token, secret: 'viastra_ai_EXAMPLE' };
	const create = answering(created, 201);
	const input = { name: 'Claude Code', expiresInDays: 30, kinds: token.kinds, mayPropose: true };
	await expect(createAiToken(input, { fetchFn: create })).resolves.toEqual(created);
	expect(create).toHaveBeenCalledWith(
		'/api/ai/tokens',
		expect.objectContaining({ method: 'POST', body: JSON.stringify(input) })
	);
});

it('changes and revokes a token by its encoded id', async () => {
	const patch = answering(token);
	const change = { areaIds: [], mayPropose: false };
	await expect(patchAiToken('a/b?c', change, { fetchFn: patch })).resolves.toEqual(token);
	expect(patch).toHaveBeenCalledWith(
		'/api/ai/tokens/a%2Fb%3Fc',
		expect.objectContaining({ method: 'PATCH', body: JSON.stringify(change) })
	);

	const revoke = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 204 }));
	await expect(revokeAiToken('a/b?c', { fetchFn: revoke })).resolves.toBeUndefined();
	expect(revoke).toHaveBeenCalledWith(
		'/api/ai/tokens/a%2Fb%3Fc/revoke',
		expect.objectContaining({ method: 'POST' })
	);
});

it('lists proposals with a status', async () => {
	const page: AiProposalPage = { proposals: [proposal], nextCursor: 'next' };
	const fetchFn = answering(page);
	await expect(listAiProposals({ status: 'accepted', limit: 2 }, { fetchFn })).resolves.toEqual(
		page
	);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/ai/proposals?status=accepted&limit=2',
		expect.objectContaining({ method: 'GET' })
	);
});

it.each([
	['accept', acceptAiProposal],
	['reject', rejectAiProposal],
	['undo', undoAiProposal]
])('can %s a proposal', async (action, run) => {
	const fetchFn = answering(proposal);
	await expect(run('a/b?c', { fetchFn })).resolves.toEqual(proposal);
	expect(fetchFn).toHaveBeenCalledWith(
		`/api/ai/proposals/a%2Fb%3Fc/${action}`,
		expect.objectContaining({ method: 'POST', body: undefined })
	);
});

it('reports a refused decision with its code', async () => {
	const fetchFn = answering({ error: 'area_archived' }, 409);
	await expect(acceptAiProposal('example', { fetchFn })).rejects.toMatchObject({
		kind: 'http',
		status: 409,
		code: 'area_archived'
	});
});

it('lists the activity of one token', async () => {
	const page: AiActivityPage = {
		items: [
			{
				id: 'example',
				tokenId: 'token',
				tokenName: 'Claude Code',
				tool: 'cari_catatan',
				kinds: ['notes'],
				results: 3,
				outcome: 'ok',
				createdAt: timestamp
			}
		],
		nextCursor: null
	};
	const fetchFn = answering(page);
	await expect(
		listAiActivity({ tokenId: 'token', cursor: 'previous' }, { fetchFn })
	).resolves.toEqual(page);
	expect(fetchFn).toHaveBeenCalledWith(
		'/api/ai/activity?tokenId=token&cursor=previous',
		expect.objectContaining({ method: 'GET' })
	);
});
