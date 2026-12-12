import type { RootFolderResponse } from '$lib/sdk';

function count(n: number, one: string, many: string): string {
	return `${n} ${n === 1 ? one : many}`;
}

/** The line under a folder that says what it holds. */
export function folderUse(folder: RootFolderResponse): string | undefined {
	if (folder.titleCount === 0) return undefined;
	return `${count(folder.titleCount, 'title has', 'titles have')} files here.`;
}

/** What the remove dialog says happens. */
export function removeEffect(folder: RootFolderResponse): string {
	const parts = ['Magpie stops importing to this folder. The files stay on disk.'];
	if (folder.titleCount > 0) {
		parts.push(
			`${count(folder.titleCount, 'title in it stops', 'titles in it stop')} being tracked.`
		);
	}
	if (folder.reviewCount > 0) {
		parts.push(
			`The ${count(folder.reviewCount, 'folder', 'folders')} waiting in scan review ${folder.reviewCount === 1 ? 'is' : 'are'} cleared.`
		);
	}
	return parts.join(' ');
}
