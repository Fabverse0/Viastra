export type AiProgram = 'claude' | 'codex';
export const programs: { value: AiProgram; label: string }[] = [
	{ value: 'claude', label: 'Claude Code' },
	{ value: 'codex', label: 'Codex' }
];

/** Over plain http the token could be read on the way, unless it never leaves the computer. */
export function isSafeOrigin(origin: string): boolean {
	const { protocol, hostname } = new URL(origin);
	return protocol === 'https:' || /^(localhost|127(\.\d+){3}|\[::1\])$/.test(hostname);
}

/**
 * The PowerShell commands of docs/mcp.md. The token itself is in none of them, so that it does not
 * end up in the history of the terminal.
 */
export function connectSteps(program: AiProgram, origin: string, prompt: string) {
	const url = `${origin}/api/mcp`;
	const variable = program === 'claude' ? 'VIASTRA_CLAUDE_TOKEN' : 'VIASTRA_CODEX_TOKEN';
	return {
		store: `$token = Read-Host '${prompt}'\n[Environment]::SetEnvironmentVariable('${variable}', $token, 'User')`,
		add:
			program === 'claude'
				? `claude mcp add --transport http --scope user viastra ${url} --header 'Authorization: Bearer \${${variable}}'`
				: `codex mcp add viastra --url ${url} --bearer-token-env-var ${variable}`,
		check: `${program} mcp list`
	};
}
