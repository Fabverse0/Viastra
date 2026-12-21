<script lang="ts">
	import PlaceholderPage from '#lib/components/PlaceholderPage.svelte';
	import { m } from '#lib/paraglide/messages.js';
</script>

<PlaceholderPage title={m.nav_today()} detail={m.today_placeholder()} />
