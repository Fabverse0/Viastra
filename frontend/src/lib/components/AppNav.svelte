<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { m } from '#lib/paraglide/messages.js';

	const items = [
		{ route: '/(app)', label: m.nav_today },
		{ route: '/(app)/goals', label: m.nav_goals },
		{ route: '/(app)/tasks', label: m.nav_tasks },
		{ route: '/(app)/inbox', label: m.nav_inbox },
		{ route: '/(app)/notes', label: m.nav_notes },
		{ route: '/(app)/log', label: m.nav_log },
		{ route: '/(app)/timeline', label: m.nav_timeline },
		{ route: '/(app)/settings', label: m.nav_settings }
	] as const;

	// A detail page keeps its section marked. Home is a prefix of every route, so it only matches itself.
	function currentState(route: (typeof items)[number]['route']) {
		if (page.route.id === route) return 'page';
		if (route !== '/(app)' && page.route.id?.startsWith(`${route}/`)) return 'true';
		return undefined;
	}
</script>

<!-- A two-row bar at the bottom of a phone, a list on the side of a wide screen. -->
<nav
	aria-label={m.nav_label()}
	class="sticky bottom-0 order-last border-t bg-background pb-[env(safe-area-inset-bottom)] md:static md:order-none md:w-48 md:shrink-0 md:border-t-0 md:border-r md:pb-0"
>
	<ul class="grid grid-cols-4 md:block">
		{#each items as item (item.route)}
			<li>
				<a
					href={resolve(item.route)}
					aria-current={currentState(item.route)}
					class="flex h-full min-h-11 touch-manipulation items-center justify-center px-1 py-2 text-center text-xs wrap-anywhere select-none hover:bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-foreground active:bg-muted aria-[current]:font-semibold aria-[current]:underline aria-[current]:underline-offset-4 md:justify-start md:px-6 md:text-base"
				>
					{item.label()}
				</a>
			</li>
		{/each}
	</ul>
</nav>
