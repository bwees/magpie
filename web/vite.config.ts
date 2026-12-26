import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vitest/config';
import { fakeApiPlugin } from './test/screens/fake-api-plugin.ts';

const DEFAULT_API_TARGET = 'http://127.0.0.1:3000';
const apiTarget = process.env.API_PROXY_TARGET ?? DEFAULT_API_TARGET;
const useFakeApi = Boolean(process.env.FAKE_API);

export default defineConfig({
	plugins: [useFakeApi && fakeApiPlugin(), tailwindcss(), sveltekit()],
	server: {
		proxy: {
			'/api': {
				target: apiTarget,
				ws: !useFakeApi,
				changeOrigin: true,
				// The live socket only accepts its own origin, so present the proxied one as the server's.
				configure: (proxy) => {
					proxy.on('proxyReqWs', (proxyReq) => proxyReq.setHeader('origin', apiTarget));
				}
			},
			'/readyz': apiTarget
		}
	},
	test: {
		include: ['src/**/*.test.ts']
	}
});
