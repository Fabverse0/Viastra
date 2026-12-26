import {
	aiKinds,
	type AiAccessInput,
	type AiKind,
	type AiToken,
	type CreateAiTokenInput
} from '#lib/api/ai.js';

/** What a token may do. Everything is closed until someone opens it. */
export type AccessForm = Required<AiAccessInput>;
type Access = Pick<AiToken, keyof AccessForm>;

export const MAX_TOKENS = 10;
/** How many days a token can work. The server allows no more than 90. */
export const dayChoices = [1, 7, 30, 60, 90];

export function blankAccess(): AccessForm {
	return { name: '', kinds: [], areaIds: [], withoutArea: false, mayPropose: false };
}

const orderedKinds = (kinds: readonly AiKind[]) => aiKinds.filter((kind) => kinds.includes(kind));

/** In a fixed order, so that the same choice always looks the same. */
export function accessForm({ name, kinds, areaIds, withoutArea, mayPropose }: Access): AccessForm {
	return {
		name,
		kinds: orderedKinds(kinds),
		areaIds: areaIds.toSorted(),
		withoutArea,
		mayPropose
	};
}

/** Only the fields that differ, because a list that is sent replaces the stored one. */
export function accessChanges(stored: Access, form: AccessForm): Partial<AiAccessInput> {
	const before = accessForm(stored);
	const after = { ...accessForm(form), name: form.name.trim() };
	const same = (one: unknown, other: unknown) => JSON.stringify(one) === JSON.stringify(other);
	return Object.fromEntries(
		Object.entries(after).filter(
			([field, value]) => !same(value, before[field as keyof AccessForm])
		)
	);
}

export function toggled<Value extends string>(
	list: readonly Value[],
	value: Value,
	on: boolean,
	order?: readonly Value[]
): Value[] {
	const chosen = new Set(list);
	if (on) chosen.add(value);
	else chosen.delete(value);
	return order ? order.filter((one) => chosen.has(one)) : [...chosen].sort();
}

/** The first thing that is missing before a token can be stored. */
export function accessProblem(
	form: AccessForm,
	days?: string
): 'name' | 'days' | 'access' | undefined {
	if (!form.name.trim()) return 'name';
	if (days === '') return 'days';
	return form.kinds.length > 0 || form.mayPropose ? undefined : 'access';
}

export function newToken(form: AccessForm, days: string): CreateAiTokenInput {
	return { ...accessForm(form), name: form.name.trim(), expiresInDays: Number(days) };
}

export type AccessHint = 'no_area' | 'timeline_alone';

/** Choices that open less than they seem to. */
export function accessHints({ kinds, areaIds, withoutArea }: AccessForm): AccessHint[] {
	const hints: AccessHint[] = [];
	const closed =
		areaIds.length === 0 &&
		// Tasks and achievements can be without an area, a goal cannot.
		(kinds.includes('goals') ||
			(!withoutArea && (kinds.includes('tasks') || kinds.includes('achievements'))));
	if (closed) hints.push('no_area');
	if (kinds.includes('timeline') && kinds.length === 1) hints.push('timeline_alone');
	return hints;
}

/** Areas have no kind of their own, so this goes by the icon and the name. */
export function isMoneyArea({ name, icon }: { name: string; icon: string }): boolean {
	return (
		icon === 'wallet' ||
		/keuangan|uang|dana|tabungan|investasi|financ|money|budget|saving/i.test(name)
	);
}

/** The state now. The server only knew the one at the time of its answer. */
export function tokenState({ status, expiresAt }: AiToken, now: Date): AiToken['status'] {
	return status === 'active' && new Date(expiresAt) <= now ? 'expired' : status;
}
