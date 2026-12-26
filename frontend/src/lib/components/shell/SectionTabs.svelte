<script lang="ts" module>
	import { resolve } from '$app/paths';
	import { m } from '#lib/paraglide/messages.js';

	// Places of the menu that hold more than one page.
	const sections = {
		timeline: [
			{ value: 'activity', label: m.section_activity, href: () => resolve('/(app)/timeline') },
			{ value: 'reviews', label: m.nav_reviews, href: () => resolve('/(app)/reviews') },
			{
				value: 'achievements',
				label: m.nav_achievements,
				href: () => resolve('/(app)/achievements')
			}
		],
		goals: [
			{ value: 'goals', label: m.nav_goals, href: () => resolve('/(app)/goals') },
			{ value: 'vision', label: m.nav_vision, href: () => resolve('/(app)/vision') }
		]
	} as const;
	type Section = keyof typeof sections;
	type Page = (typeof sections)[Section][number]['value'];
</script>

<script lang="ts">
	import { goto } from '$app/navigation';
	import Tabs from '#lib/components/ui/Tabs.svelte';

	let { section, value }: { section: Section; value: Page } = $props();

	const pages = $derived(sections[section]);

	function open(next: Page) {
		const href = pages.find((page) => page.value === next)?.href();
		// The path is resolved above.
		// eslint-disable-next-line svelte/no-navigation-without-resolve
		if (href) void goto(href);
	}
</script>

<Tabs
	items={pages.map((page) => ({ value: page.value, label: page.label() }))}
	{value}
	label={section === 'timeline' ? m.nav_timeline() : m.nav_goals()}
	onchange={open}
/>
