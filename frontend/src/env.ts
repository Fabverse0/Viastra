import { defineEnvVars } from '@sveltejs/kit/env';

export const variables = defineEnvVars({
	PUBLIC_API_BASE_URL: {
		public: true,
		static: true,
		description: 'Origin of the Viastra backend, without a trailing slash',
		schema: (value) => {
			if (!value || !URL.canParse(value) || value.endsWith('/')) {
				throw new Error('expected a URL without a trailing slash, see .env.example');
			}
			return value;
		}
	}
});
