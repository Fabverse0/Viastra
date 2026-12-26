import { describe, expect, it } from 'vitest';
import { connectSteps, isSafeOrigin } from './connect';

describe('connectSteps', () => {
	it('writes the commands of docs/mcp.md with the address of this app', () => {
		const claude = connectSteps('claude', 'https://viastra.example', 'Tempel token');
		expect(claude.store).toBe(
			"$token = Read-Host 'Tempel token'\n[Environment]::SetEnvironmentVariable('VIASTRA_CLAUDE_TOKEN', $token, 'User')"
		);
		expect(claude.add).toBe(
			"claude mcp add --transport http --scope user viastra https://viastra.example/api/mcp --header 'Authorization: Bearer ${VIASTRA_CLAUDE_TOKEN}'"
		);
		expect(claude.check).toBe('claude mcp list');

		const codex = connectSteps('codex', 'http://localhost:5173', 'Tempel token');
		expect(codex.store).toContain("'VIASTRA_CODEX_TOKEN'");
		expect(codex.add).toBe(
			'codex mcp add viastra --url http://localhost:5173/api/mcp --bearer-token-env-var VIASTRA_CODEX_TOKEN'
		);
	});
});

describe('isSafeOrigin', () => {
	it.each([
		['https://viastra.example', true],
		['http://localhost:5173', true],
		['http://127.0.0.1:8081', true],
		['http://[::1]:8081', true],
		['http://192.168.1.20:5173', false],
		['http://localhost.evil.example', false],
		['http://127.0.0.1.evil.example', false],
		['http://viastra.example', false]
	])('%s', (origin, expected) => {
		expect(isSafeOrigin(origin)).toBe(expected);
	});
});
