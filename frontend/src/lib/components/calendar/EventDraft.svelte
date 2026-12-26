<script lang="ts">
	import { untrack } from 'svelte';
	import type { CalendarEvent } from '#lib/api/calendar.js';
	import { eventChanges, eventForm } from '#lib/calendar/event-form.js';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { draftStore } from '#lib/data/kept-drafts.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import type { SeriesDraft } from './types.js';

	// Shows nothing. The form sits in a dialog, which forgets its content when it closes, while the
	// draft can only start once the event is there.
	let {
		event,
		userId,
		onready
	}: { event: CalendarEvent; userId: string; onready: (draft: SeriesDraft) => void } = $props();

	const draft = useDraft(
		() => event,
		eventForm,
		eventChanges,
		untrack(() => draftStore(userId, `event.${event.id}`))
	);
	guardUnsaved(() => draft.changed);
	untrack(() => onready(draft));
</script>
