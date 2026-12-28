<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import { MIGRATION_PATH } from './migration';
</script>

<SettingRow
	id="arr-import"
	label="Import from Sonarr/Radarr"
	help="Titles, files, quality profiles, custom formats, the blocklist and history. A dry run comes first."
	inline
>
	<Button id="arr-import" variant="outline" href={MIGRATION_PATH}>Open</Button>
</SettingRow>
