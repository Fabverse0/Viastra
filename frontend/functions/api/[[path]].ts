// Cloudflare Pages runs this for /api and everything under it.
import { proxy } from '../../src/lib/edge/proxy.js';

type Context = { request: Request; env: { BACKEND_URL?: string } };

export const onRequest = ({ request, env }: Context) => proxy(request, env.BACKEND_URL);
