<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { MIGRATION_PATH } from '$lib/migration/migration';
	import { SettingsSection, settingsPath } from '$lib/settings/sections';
	import { getShell } from '$lib/shell/shell-state.svelte';

	/** The start of a new install: the ways to put the first titles in the library. */
	const shell = getShell();
</script>

<p class="type-row mb-3">Your library has no titles.</p>
<div class="flex flex-wrap gap-2">
	<Button onclick={() => shell.search.show()}>Add a title</Button>
	<Button variant="outline" href={settingsPath(SettingsSection.LIBRARY)}>Scan folders</Button>
	<Button variant="outline" href={MIGRATION_PATH}>Import from Radarr or Sonarr</Button>
</div>
