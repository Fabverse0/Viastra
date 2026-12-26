// Runs on Cloudflare, not in the browser. The browser sees one address for the app and the
// API, so /api is passed on from there to the backend. See docs/adr/0026.

const GATEWAY_ERRORS = new Set([502, 503, 504]);
const LOOPBACK = new Set(['localhost', '127.0.0.1']);

export async function proxy(
	request: Request,
	backendUrl: string | undefined,
	fetchFn: typeof fetch = fetch
): Promise<Response> {
	const target = targetUrl(request.url, backendUrl);
	if (!target) return failure(500, 'proxy_not_configured');

	let response: Response;
	try {
		response = await fetchFn(new Request(target, request), {
			redirect: 'manual',
			cache: 'no-store'
		});
	} catch {
		// The cause can name the backend, so it is not passed on.
		return isRead(request) ? failure(503, 'server_starting') : failure(502, 'outcome_unknown');
	}

	// The backend puts X-Request-Id on every answer. A gateway error or a web page without it
	// comes from the hosting in front of a server that is waking up.
	const fromHosting =
		!response.headers.has('X-Request-Id') &&
		(GATEWAY_ERRORS.has(response.status) ||
			isWebPage(response) ||
			// Railway answers 404 for a server that is not running at all.
			response.headers.get('X-Railway-Fallback') === 'true');
	if (!fromHosting) return response;

	await response.body?.cancel();
	// The backend may have done the work before the way back broke, so nobody may be told that
	// it is safe to send it again.
	if (!isRead(request) && (response.status === 502 || response.status === 504)) {
		return failure(502, 'outcome_unknown');
	}
	return failure(503, 'server_starting');
}

/** The backend address with the caller's path and query. Nothing else of the caller counts. */
function targetUrl(requestUrl: string, backendUrl: string | undefined): URL | undefined {
	if (!backendUrl || !URL.canParse(backendUrl)) return undefined;
	const target = new URL(backendUrl);
	const secure = target.protocol === 'https:';
	if (!secure && !(target.protocol === 'http:' && LOOPBACK.has(target.hostname))) return undefined;

	// Set one by one, because a path such as //other.example would replace the host if resolved.
	const { pathname, search } = new URL(requestUrl);
	target.pathname = pathname;
	target.search = search;
	return target;
}

function isRead(request: Request): boolean {
	return request.method === 'GET' || request.method === 'HEAD';
}

function isWebPage(response: Response): boolean {
	return response.headers.get('Content-Type')?.startsWith('text/html') ?? false;
}

function failure(status: number, error: string): Response {
	return new Response(JSON.stringify({ error }), {
		status,
		headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' }
	});
}
