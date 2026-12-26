import { resolve } from '$app/paths';
import type {
	AiActivity,
	AiKind,
	AiProposal,
	AiProposalStatus,
	AiToken,
	AiTool
} from '#lib/api/ai.js';
import { m } from '#lib/paraglide/messages.js';

export const kindLabels: Record<AiKind, { label: () => string; detail: () => string }> = {
	goals: { label: m.ai_kind_goals, detail: m.ai_kind_goals_detail },
	tasks: { label: m.ai_kind_tasks, detail: m.ai_kind_tasks_detail },
	notes: { label: m.ai_kind_notes, detail: m.ai_kind_notes_detail },
	timeline: { label: m.ai_kind_timeline, detail: m.ai_kind_timeline_detail },
	daily_log: { label: m.ai_kind_daily_log, detail: m.ai_kind_daily_log_detail },
	mood: { label: m.ai_kind_mood, detail: m.ai_kind_mood_detail },
	reviews: { label: m.ai_kind_reviews, detail: m.ai_kind_reviews_detail },
	achievements: { label: m.ai_kind_achievements, detail: m.ai_kind_achievements_detail }
};

export const stateLabels: Record<AiToken['status'], () => string> = {
	active: m.ai_state_active,
	expired: m.ai_state_expired,
	revoked: m.ai_state_revoked
};

export const statusLabels: Record<AiProposalStatus, () => string> = {
	pending: m.ai_status_pending,
	accepted: m.ai_status_accepted,
	rejected: m.ai_status_rejected,
	undone: m.ai_status_undone
};

export const typeLabels: Record<
	AiProposal['type'],
	{ title: () => string; accept: () => string; open: () => string; date: () => string }
> = {
	task: {
		title: m.ai_type_task,
		accept: m.ai_accept_task,
		open: m.ai_open_task,
		date: m.ai_date_due
	},
	note: {
		title: m.ai_type_note,
		accept: m.ai_accept_note,
		open: m.ai_open_note,
		date: m.ai_date_due
	},
	achievement: {
		title: m.ai_type_achievement,
		accept: m.ai_accept_achievement,
		open: m.ai_open_achievement,
		date: m.ai_date_achieved
	}
};

/** Where the thing is that accepting made. */
export function resultHref({ type, resultId: id }: AiProposal): string | undefined {
	if (id === null) return undefined;
	if (type === 'task') return resolve('/(app)/tasks/[id]', { id });
	if (type === 'note') return resolve('/(app)/notes/[id]', { id });
	return resolve('/(app)/achievements/[id]', { id });
}

export const toolLabels: Record<AiTool, () => string> = {
	cari_catatan: m.ai_tool_notes,
	ringkas_periode: m.ai_tool_summary,
	progres_goal: m.ai_tool_goals,
	timeline: m.ai_tool_timeline,
	usul_tugas: m.ai_tool_task,
	usul_catatan: m.ai_tool_note,
	usul_pencapaian: m.ai_tool_achievement,
	unknown: m.ai_tool_unknown
};

export const outcomeLabels: Record<AiActivity['outcome'], () => string> = {
	ok: m.ai_outcome_ok,
	refused: m.ai_outcome_refused,
	failed: m.ai_outcome_failed,
	limited: m.ai_outcome_limited
};
