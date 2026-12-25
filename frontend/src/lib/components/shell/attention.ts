import { getTodayLog } from '#lib/api/dailylog.js';
import { listInbox, type InboxPage } from '#lib/api/inbox.js';
import { getTaskDay, type Task, type TaskDay } from '#lib/api/tasks.js';
import { planDay } from '#lib/tasks/day.js';

export type Attention = {
	/** Today, as the backend sees it. */
	date: string;
	/** Tasks of today that are still open, the focus included. */
	openToday: number;
	/** Open tasks with a due date before today. */
	late: Task[];
	inbox: number;
	/** Whether the Inbox holds even more. */
	inboxMore: boolean;
};

const INBOX_LIMIT = 100;

export function summarize(day: TaskDay, inbox: InboxPage): Attention {
	const { focus, open } = planDay(day);
	return {
		date: day.date,
		openToday: open.length + focus.filter(({ status }) => status === 'open').length,
		late: day.overdueTasks,
		inbox: inbox.items.length,
		inboxMore: inbox.nextCursor !== null
	};
}

export async function loadAttention(signal: AbortSignal): Promise<Attention> {
	const { date } = await getTodayLog({ signal });
	const [day, inbox] = await Promise.all([
		getTaskDay(date, { signal }),
		listInbox({ status: 'pending', limit: INBOX_LIMIT }, { signal })
	]);
	return summarize(day, inbox);
}
