<script lang="ts">
	import SectionTabs from '#lib/components/shell/SectionTabs.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import { m } from '#lib/paraglide/messages.js';
</script>

<PageHeader title={m.nav_vision()}>
	{#snippet tabs()}<SectionTabs section="goals" value="vision" />{/snippet}
</PageHeader>
