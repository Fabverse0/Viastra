<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import { m } from '#lib/paraglide/messages.js';
	import AreaIcon from './AreaIcon.svelte';

	let { area }: { area?: Pick<Area, 'name' | 'icon' | 'color'> | null } = $props();
</script>

<span class="inline-flex min-w-0 items-center gap-2 font-semibold">
	<AreaIcon {area} />
	<span class="min-w-0 wrap-anywhere">{area?.name ?? m.ui_no_area()}</span>
</span>
