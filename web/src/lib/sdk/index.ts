import * as client from './client';
import { REQUEST_TIMEOUT_MS, RequestTimeoutError, withTimeout } from './request-timeout';

const apiBaseUrl = import.meta.env.VITE_API_BASE_URL ?? '';

client.defaults.baseUrl = apiBaseUrl;
client.defaults.fetch = withTimeout(REQUEST_TIMEOUT_MS);

export * from './client';
export { apiBaseUrl };
export { REQUEST_TIMEOUT_MS, RequestTimeoutError };

/** Stable codes of the server's problems that the app reacts to. */
export enum ProblemCode {
	SETUP_REQUIRED = 'setup_required',
	INVALID_CREDENTIALS = 'invalid_credentials',
	JELLYFIN_UNAVAILABLE = 'jellyfin_unavailable',
	JELLYFIN_USER_DISABLED = 'jellyfin_user_disabled',
	USER_DISABLED = 'user_disabled',
	QUICK_CONNECT_EXPIRED = 'quick_connect_expired'
}

function problemOf(error: unknown): Partial<client.Problem> | undefined {
	return (error as { data?: Partial<client.Problem> })?.data;
}

export function apiErrorMessage(
	error: unknown,
	fallback = 'Something went wrong. Please try again.'
): string {
	if (error instanceof RequestTimeoutError) return error.message;
	const problem = problemOf(error);
	return (
		problem?.errors?.map(({ field, message }) => `${field} ${message}`).join('. ') ||
		problem?.detail ||
		problem?.title ||
		fallback
	);
}

export function apiErrorStatus(error: unknown): number | undefined {
	return (error as { status?: number })?.status;
}

export function apiProblemCode(error: unknown): string | undefined {
	return problemOf(error)?.code;
}
