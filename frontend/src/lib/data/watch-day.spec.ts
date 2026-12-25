import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { watchDay } from './watch-day';

function fakePage() {
	const page = Object.assign(new EventTarget(), { visibilityState: 'visible' });
	return page as typeof page & Pick<Document, 'visibilityState'>;
}

let shown: string | undefined;
const refresh = vi.fn();

beforeEach(() => {
	vi.useFakeTimers({ now: new Date('2027-01-04T19:58:30Z') });
	shown = '2027-01-04';
	refresh.mockReset();
});
afterEach(() => vi.useRealTimers());

it('loads again once the day starts at 03:00', () => {
	const stop = watchDay('Asia/Jakarta', () => shown, refresh, fakePage());
	vi.advanceTimersByTime(60_000);
	expect(refresh).not.toHaveBeenCalled();
	vi.advanceTimersByTime(60_000);
	expect(refresh).toHaveBeenCalledOnce();
	shown = '2027-01-05';
	vi.advanceTimersByTime(600_000);
	expect(refresh).toHaveBeenCalledOnce();
	stop();
});

it('waits while the page is hidden, and checks when it is back', () => {
	const page = fakePage();
	const stop = watchDay('Asia/Jakarta', () => shown, refresh, page);
	page.visibilityState = 'hidden';
	vi.advanceTimersByTime(600_000);
	expect(refresh).not.toHaveBeenCalled();
	page.visibilityState = 'visible';
	page.dispatchEvent(new Event('visibilitychange'));
	expect(refresh).toHaveBeenCalledOnce();
	stop();
	vi.advanceTimersByTime(600_000);
	page.dispatchEvent(new Event('visibilitychange'));
	expect(refresh).toHaveBeenCalledOnce();
});

it('does nothing before the first data', () => {
	shown = undefined;
	const stop = watchDay('Asia/Jakarta', () => shown, refresh, fakePage());
	vi.advanceTimersByTime(600_000);
	stop();
	expect(refresh).not.toHaveBeenCalled();
});
