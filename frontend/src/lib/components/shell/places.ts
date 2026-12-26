import type { Component } from 'svelte';
import CalendarBlankIcon from 'phosphor-svelte/lib/CalendarBlankIcon';
import CheckSquareIcon from 'phosphor-svelte/lib/CheckSquareIcon';
import FootprintsIcon from 'phosphor-svelte/lib/FootprintsIcon';
import NotebookIcon from 'phosphor-svelte/lib/NotebookIcon';
import SlidersHorizontalIcon from 'phosphor-svelte/lib/SlidersHorizontalIcon';
import SunIcon from 'phosphor-svelte/lib/SunIcon';
import TargetIcon from 'phosphor-svelte/lib/TargetIcon';
import TrayIcon from 'phosphor-svelte/lib/TrayIcon';
import type { IconComponentProps } from 'phosphor-svelte';
import { m } from '#lib/paraglide/messages.js';

export type PlaceRoute =
	| '/(app)'
	| '/(app)/calendar'
	| '/(app)/tasks'
	| '/(app)/goals'
	| '/(app)/timeline'
	| '/(app)/notes'
	| '/(app)/inbox'
	| '/(app)/settings';

export type Place = {
	route: PlaceRoute;
	label: () => string;
	icon: Component<IconComponentProps>;
};

export const today: Place = { route: '/(app)', label: m.nav_today, icon: SunIcon };
export const calendar: Place = {
	route: '/(app)/calendar',
	label: m.calendar_nav,
	icon: CalendarBlankIcon
};
export const tasks: Place = { route: '/(app)/tasks', label: m.nav_tasks, icon: CheckSquareIcon };
const goals: Place = { route: '/(app)/goals', label: m.nav_goals, icon: TargetIcon };
const timeline: Place = {
	route: '/(app)/timeline',
	label: m.nav_timeline,
	icon: FootprintsIcon
};
const notes: Place = { route: '/(app)/notes', label: m.nav_notes, icon: NotebookIcon };
export const inbox: Place = { route: '/(app)/inbox', label: m.nav_inbox, icon: TrayIcon };
export const settings: Place = {
	route: '/(app)/settings',
	label: m.nav_settings,
	icon: SlidersHorizontalIcon
};

/** The pill at the top of a laptop. */
export const pill = [today, calendar, tasks, goals, timeline, notes];
/** What a phone keeps behind the last button of its bar. */
export const more = [goals, timeline, notes, inbox, settings];
