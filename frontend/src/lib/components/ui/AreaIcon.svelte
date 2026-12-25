<script lang="ts">
	import type { Area } from '#lib/api/areas.js';
	import { areaIcons, areaTones } from '#lib/areas/look.js';

	let {
		area,
		size = '1.25rem'
	}: {
		/** Without an area it is a grey circle. */
		area?: Pick<Area, 'icon' | 'color'> | null;
		size?: string;
	} = $props();

	const Icon = $derived(areaIcons[area?.icon ?? 'circle']);
</script>

<Icon
	weight="fill"
	{size}
	color={areaTones[area?.color ?? 'gray'].strong}
	class="shrink-0"
	aria-hidden="true"
/>
