<script lang="ts">
	import { Switch } from '$lib/components/ui/switch';
	import { getSession } from '$lib/session/session.svelte';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import { OwnTitlesSetting } from './own-titles.svelte';

	const setting = new OwnTitlesSetting(getSession());
</script>

<SettingRow
	id="only-own-titles"
	label="Show only my titles"
	help="Jellyfin and your notifications show only the titles you requested or added. Other people's titles stay in the library, but you don't see them."
	inline
>
	<Switch
		id="only-own-titles"
		checked={setting.on}
		disabled={setting.saving}
		onCheckedChange={(checked) => setting.set(checked)}
	/>
</SettingRow>
