<script lang="ts">
	import { untrack } from 'svelte';
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import type { Area } from '#lib/api/areas.js';
	import { createEvent, patchEvent } from '#lib/api/calendar.js';
	import { createTask, patchTask } from '#lib/api/tasks.js';
	import { endsTooEarly, newEvent, type Span } from '#lib/calendar/event-form.js';
	import {
		blankForm,
		newFormChanges,
		newPlannedTask,
		placedForm,
		type NewForm
	} from '#lib/calendar/new-form.js';
	import DraftNotice from '#lib/components/DraftNotice.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { useDraft } from '#lib/data/draft.svelte.js';
	import { draftStore } from '#lib/data/kept-drafts.js';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import CalendarError from './CalendarError.svelte';
	import EventFields from './EventFields.svelte';
	import { eventLabels } from './labels.js';

	let {
		areas,
		today,
		userId,
		span,
		compact = false,
		oncreated
	}: {
		areas: Area[];
		today: string;
		userId: string;
		/** The hour to propose when nothing was pointed at. */
		span: Span;
		/** Only the plus, where there is no room for words. */
		compact?: boolean;
		oncreated: (date: string) => void;
	} = $props();

	const action = new Action();
	let open = $state(false);
	let blank = $state.raw(untrack(() => blankForm(span)));
	// Outside the dialog, so that closing it does not lose what was typed.
	const draft = useDraft(
		() => blank,
		(stored) => ({ ...stored, repeat: { ...stored.repeat, weekdays: [...stored.repeat.weekdays] } }),
		newFormChanges,
		untrack(() => draftStore(userId, 'event.new'))
	);
	const typed = $derived(draft.form.title.trim() !== '' || draft.form.notes.trim() !== '');
	guardUnsaved(() => typed);
	const label = $derived(typed ? m.event_resume_new() : m.event_new());

	/** Opens the form, on the hours that were pointed at. */
	export function start(at?: Span) {
		if (!typed) {
			draft.discard();
			blank = blankForm(at ?? span);
			draft.follow(blank);
		} else if (at) {
			draft.form = placedForm(draft.form, at);
		}
		open = true;
	}

	async function create(event: SubmitEvent) {
		event.preventDefault();
		const form = $state.snapshot(draft.form) as NewForm;
		if (action.pending || (form.kind === 'event' && endsTooEarly(form))) return;
		if (form.kind === 'task' && form.startTime === form.endTime) return;
		await action.run(
			async () => {
				if (form.kind === 'task') {
					const { id, plan } = await createTask(newPlannedTask(form));
					return {
						date: plan?.date ?? form.startDate,
						undo: () => patchTask(id, { archived: true })
					};
				}
				const { id, startDate } = await createEvent(newEvent(form));
				return { date: startDate, undo: () => patchEvent(id, { archived: true }) };
			},
			({ date, undo }) => {
				draft.discard();
				open = false;
				oncreated(date);
				toast.show({
					text: m.event_created({ title: form.title.trim() }),
					undo: async () => {
						await undo();
						await refreshAll();
					}
				});
			}
		);
	}

	/** Nothing is stored yet, so another proposed hour is not a change from another device. */
	const notice = {
		get restored() {
			return draft.restored;
		},
		get changed() {
			return draft.changed;
		},
		conflicts: [],
		other: <Field extends keyof NewForm>(field: Field) => draft.other(field),
		takeOther: () => {},
		discard: () => draft.discard()
	};
</script>

{#if compact}
	<button type="button" class="icon-button solid" aria-label={label} onclick={() => start()}>
		<PlusIcon weight="bold" aria-hidden="true" />
		{#if typed}<span class="dot"></span>{/if}
	</button>
{:else}
	<button type="button" class="button-solid" onclick={() => start()}>
		<PlusIcon weight="bold" size="1.125rem" aria-hidden="true" />
		{label}
	</button>
{/if}

<Dialog bind:open title={m.event_new()}>
	<form onsubmit={create}>
		<Tabs
			items={[
				{ value: 'event', label: m.event_kind_event() },
				{ value: 'task', label: m.event_kind_task() }
			]}
			value={draft.form.kind}
			label={m.event_kind()}
			size="small"
			fill
			onchange={(kind: NewForm['kind']) => (draft.form.kind = kind)}
		/>
		<div class="mt-4" data-autofocus>
			<EventFields
				bind:form={draft.form}
				{areas}
				{today}
				task={draft.form.kind === 'task'}
			/>
		</div>
		<DraftNotice draft={notice} labels={eventLabels} describe={() => ''} />
		<CalendarError error={action.error} />
		<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
			{action.pending
				? m.saving()
				: draft.form.kind === 'task'
					? m.event_add_task()
					: m.event_add()}
		</button>
	</form>
</Dialog>

<style>
	.solid {
		background: var(--color-ink);
		color: var(--color-on-ink);
	}
	.solid:active {
		background: var(--color-ink-hover);
	}
	.dot {
		position: absolute;
		top: 0;
		right: 0;
		width: 0.75rem;
		height: 0.75rem;
		border: 2px solid var(--color-ground);
		border-radius: 50%;
		background: var(--color-ink);
	}
</style>
