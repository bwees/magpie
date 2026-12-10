import { describe, expect, it } from 'vitest';
import { NavRole } from '$lib/navigation/nav';
import {
	AuthRoute,
	isAuthRoute,
	redirectFor,
	Role,
	SessionState,
	SessionStatus
} from './session.svelte';
import type { MeResponse } from '$lib/sdk';

function adminMe(setupInProgress: boolean): MeResponse {
	return {
		id: '01JADMIN',
		username: 'admin',
		displayName: 'admin',
		role: 'ADMIN',
		localAdmin: true,
		setupInProgress,
		permissions: {
			autoApproveMovies: true,
			autoApproveTv: true,
			reportIssues: true,
			viewOthersRequests: true,
			manageFiles: true
		}
	};
}

const HOME = '/';
const SETTINGS = '/settings/general';
const NOTIFICATIONS = '/settings/notifications';
const ADMIN = NavRole.ADMIN;
const REQUESTER = NavRole.REQUESTER;

describe('redirectFor', () => {
	it('sends everyone to the wizard until the admin exists', () => {
		expect(redirectFor(SessionStatus.SETUP_REQUIRED, HOME, false, ADMIN)).toBe(AuthRoute.SETUP);
		expect(redirectFor(SessionStatus.SETUP_REQUIRED, AuthRoute.SIGN_IN, false, ADMIN)).toBe(
			AuthRoute.SETUP
		);
		expect(
			redirectFor(SessionStatus.SETUP_REQUIRED, AuthRoute.SETUP, false, ADMIN)
		).toBeUndefined();
	});

	it('sends signed-out visitors to sign-in, including from the wizard', () => {
		expect(redirectFor(SessionStatus.SIGNED_OUT, SETTINGS, false, ADMIN)).toBe(AuthRoute.SIGN_IN);
		expect(redirectFor(SessionStatus.SIGNED_OUT, AuthRoute.SETUP, false, ADMIN)).toBe(
			AuthRoute.SIGN_IN
		);
		expect(redirectFor(SessionStatus.SIGNED_OUT, AuthRoute.SIGN_IN, false, ADMIN)).toBeUndefined();
	});

	it('keeps the wizard open only while the server says setup is in progress', () => {
		expect(redirectFor(SessionStatus.SIGNED_IN, AuthRoute.SETUP, true, ADMIN)).toBeUndefined();
		expect(redirectFor(SessionStatus.SIGNED_IN, AuthRoute.SETUP, false, ADMIN)).toBe(HOME);
	});

	it('resumes the wizard after a reload until the admin finishes it', () => {
		expect(redirectFor(SessionStatus.SIGNED_IN, HOME, true, ADMIN)).toBe(AuthRoute.SETUP);
		expect(redirectFor(SessionStatus.SIGNED_IN, SETTINGS, true, ADMIN)).toBe(AuthRoute.SETUP);
	});

	it('moves signed-in users off the sign-in page and leaves app pages alone', () => {
		expect(redirectFor(SessionStatus.SIGNED_IN, AuthRoute.SIGN_IN, false, ADMIN)).toBe(HOME);
		expect(redirectFor(SessionStatus.SIGNED_IN, SETTINGS, false, ADMIN)).toBeUndefined();
	});

	it('sends requesters home from admin-only pages but keeps notification settings', () => {
		expect(redirectFor(SessionStatus.SIGNED_IN, SETTINGS, false, REQUESTER)).toBe(HOME);
		expect(redirectFor(SessionStatus.SIGNED_IN, '/movies', false, REQUESTER)).toBe(HOME);
		expect(redirectFor(SessionStatus.SIGNED_IN, NOTIFICATIONS, false, REQUESTER)).toBeUndefined();
		expect(redirectFor(SessionStatus.SIGNED_IN, '/requests', false, REQUESTER)).toBeUndefined();
	});

	it('lets file managers open Activity but not its admin sub-pages', () => {
		const manager = NavRole.FILE_MANAGER;
		expect(redirectFor(SessionStatus.SIGNED_IN, '/activity', false, manager)).toBeUndefined();
		expect(redirectFor(SessionStatus.SIGNED_IN, '/activity/agents', false, manager)).toBe(HOME);
		expect(redirectFor(SessionStatus.SIGNED_IN, SETTINGS, false, manager)).toBe(HOME);
		expect(redirectFor(SessionStatus.SIGNED_IN, '/activity', false, REQUESTER)).toBe(HOME);
	});

	it('waits while the session loads', () => {
		expect(redirectFor(SessionStatus.LOADING, SETTINGS, false, REQUESTER)).toBeUndefined();
	});
});

describe('SessionState', () => {
	it('starts the wizard for an admin whose setup is in progress', () => {
		const session = new SessionState();
		session.signedIn(adminMe(true));
		expect(session.wizardActive).toBe(true);
		session.finishWizard();
		expect(session.wizardActive).toBe(false);
		session.signedIn(adminMe(false));
		expect(session.wizardActive).toBe(false);
	});
});

describe('isAuthRoute', () => {
	it('matches only the pages without the shell', () => {
		expect(isAuthRoute(AuthRoute.SIGN_IN)).toBe(true);
		expect(isAuthRoute(AuthRoute.SETUP)).toBe(true);
		expect(isAuthRoute(SETTINGS)).toBe(false);
	});
});

describe('title capabilities', () => {
	const NO_PERMISSIONS = {
		autoApproveMovies: false,
		autoApproveTv: false,
		manageFiles: false,
		reportIssues: false,
		viewOthersRequests: false
	};

	function signedIn(role: Role): SessionState {
		const session = new SessionState();
		session.signedIn({
			id: 'U1',
			username: 'user',
			displayName: 'User',
			localAdmin: false,
			role,
			setupInProgress: false,
			permissions: NO_PERMISSIONS
		});
		return session;
	}

	it('lets only admins manage a title', () => {
		expect(signedIn(Role.ADMIN).canManageTitle).toBe(true);
		expect(signedIn(Role.REQUESTER).canManageTitle).toBe(false);
	});

	it('lets requesters request seasons, since admins monitor them directly', () => {
		expect(signedIn(Role.REQUESTER).canRequestSeasons).toBe(true);
		expect(signedIn(Role.ADMIN).canRequestSeasons).toBe(false);
	});

	it('gives no title capability while signed out', () => {
		const session = new SessionState();
		expect(session.canManageTitle).toBe(false);
		expect(session.canRequestSeasons).toBe(false);
	});
});
