import type {
	CreateGoalEntryInput,
	CreateGoalInput,
	CreateMilestoneInput,
	Goal,
	GoalEntry,
	Milestone,
	PatchGoalEntryInput,
	PatchGoalInput,
	PatchMilestoneInput,
	ProgressType
} from '#lib/api/goals.js';
import { currentDay } from '#lib/dates.js';
import { formatNumber, readNumber, wholePercent } from '#lib/numbers.js';

/** An empty or wrong text becomes 0, which the backend refuses as an amount. */
const amountOf = (text: string): number => readNumber(text) ?? 0;

/** A textarea writes every line break as \n, also in text that was stored with \r\n. */
function sameText(one: string, other: string): boolean {
	return one === other || one.replace(/\r\n?/g, '\n') === other.replace(/\r\n?/g, '\n');
}

export type GoalForm = {
	areaId: string;
	title: string;
	description: string;
	startDate: string;
	endDate: string;
	progressType: ProgressType;
	/** As it was typed. */
	targetValue: string;
	unit: string;
};

export function emptyGoalForm(today: string): GoalForm {
	return {
		areaId: '',
		title: '',
		description: '',
		startDate: today,
		endDate: '',
		progressType: 'auto',
		targetValue: '',
		unit: ''
	};
}

/**
 * The draft that the form of a new goal opens with. It does not wait for the backend,
 * whose day is taken when it has arrived.
 */
export function draftGoal(
	draft: GoalForm | undefined,
	today: string | undefined,
	timeZone: string,
	now?: Date
): GoalForm {
	return draft ?? emptyGoalForm(today ?? currentDay(timeZone, now));
}

export function goalForm(goal: Goal): GoalForm {
	const { areaId, title, description, startDate, endDate, progressType, unit } = goal;
	const targetValue = goal.targetValue === null ? '' : formatNumber(goal.targetValue);
	return { areaId, title, description, startDate, endDate, progressType, targetValue, unit };
}

export function newGoal(form: GoalForm): CreateGoalInput {
	const { areaId, description, startDate, endDate, progressType } = form;
	const shared = { areaId, title: form.title.trim(), description, startDate, endDate };
	if (progressType !== 'target') return { ...shared, progressType };
	return {
		...shared,
		progressType,
		targetValue: amountOf(form.targetValue),
		unit: form.unit.trim()
	};
}

/** Returns only the fields that differ, so that nothing changed elsewhere is overwritten. */
export function goalChanges(goal: Goal, form: GoalForm): PatchGoalInput {
	const changes: PatchGoalInput = {};
	const title = form.title.trim();
	const unit = form.unit.trim();
	if (form.areaId !== goal.areaId) changes.areaId = form.areaId;
	if (title !== goal.title) changes.title = title;
	if (!sameText(form.description, goal.description)) changes.description = form.description;
	if (form.startDate !== goal.startDate) changes.startDate = form.startDate;
	if (form.endDate !== goal.endDate) changes.endDate = form.endDate;
	const becomes = form.progressType !== goal.progressType;
	if (becomes) changes.progressType = form.progressType;
	if (form.progressType === 'target') {
		// The backend may still hold an earlier target that it does not show for other types.
		const targetValue = amountOf(form.targetValue);
		if (becomes || targetValue !== goal.targetValue) changes.targetValue = targetValue;
		if (becomes || unit !== goal.unit) changes.unit = unit;
	}
	return changes;
}

export type PercentForm = {
	/** As it was typed. */
	value: string;
};

export function percentForm({ manualProgress }: Goal): PercentForm {
	return { value: formatNumber(manualProgress) };
}

/** An empty or wrong text becomes a value that the backend refuses, because 0 is a real percentage. */
export function percentChanges({ manualProgress }: Goal, { value }: PercentForm): PatchGoalInput {
	const percent = readNumber(value, wholePercent) ?? -1;
	return percent === manualProgress ? {} : { manualProgress: percent };
}

export type MilestoneForm = {
	title: string;
	/** Empty for no due date. */
	dueDate: string;
	celebrate: boolean;
};

export function milestoneForm({ title, dueDate, celebrate }: Milestone): MilestoneForm {
	return { title, dueDate: dueDate ?? '', celebrate };
}

export function newMilestone(form: MilestoneForm): CreateMilestoneInput {
	return {
		title: form.title.trim(),
		dueDate: form.dueDate || null,
		celebrate: form.celebrate
	};
}

export function milestoneChanges(milestone: Milestone, form: MilestoneForm): PatchMilestoneInput {
	const { title, dueDate, celebrate } = newMilestone(form);
	return {
		...(title !== milestone.title && { title }),
		...(dueDate !== milestone.dueDate && { dueDate }),
		...(celebrate !== milestone.celebrate && { celebrate })
	};
}

export type EntryForm = {
	/** As it was typed. */
	value: string;
	note: string;
	date: string;
};

export function entryForm({ value, note, date }: GoalEntry): EntryForm {
	return { value: formatNumber(value), note, date };
}

export function newEntry({ value, note, date }: EntryForm): CreateGoalEntryInput {
	return { value: amountOf(value), note, date };
}

/** An emptied field counts as a change too, or a refresh would fill it again while typing. */
export function entryChanges(entry: GoalEntry, form: EntryForm): PatchGoalEntryInput {
	const value = amountOf(form.value);
	return {
		...(value !== entry.value && { value }),
		...(!sameText(form.note, entry.note) && { note: form.note }),
		...(form.date !== entry.date && { date: form.date })
	};
}

/** Moves one ID a number of places. It stays put when it is unknown or would leave the list. */
export function moved(ids: readonly string[], id: string, places: number): string[] {
	const from = ids.indexOf(id);
	const to = from + places;
	if (from < 0 || to < 0 || to >= ids.length) return [...ids];
	const order = ids.toSpliced(from, 1);
	return order.toSpliced(to, 0, id);
}

/** Moves one ID among some of the list. The others keep their place. */
export function movedWithin(
	ids: readonly string[],
	among: readonly string[],
	id: string,
	places: number
): string[] {
	const order = moved(among, id, places);
	return ids.map((one) => (among.includes(one) ? order.shift()! : one));
}
