import type { BeforeNavigate } from '$app/navigation';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { guardUnsaved } from './unsaved';

const callbacks = vi.hoisted(() => [] as ((navigation: BeforeNavigate) => void)[]);
vi.mock('$app/navigation', () => ({
	beforeNavigate: (callback: (navigation: BeforeNavigate) => void) => callbacks.push(callback)
}));

const confirm = vi.fn<(text: string) => boolean>();
vi.stubGlobal('confirm', confirm);

function leave(to: string | null) {
	const cancel = vi.fn();
	const target = (path: string) => ({ url: new URL(path, 'http://localhost') });
	const navigation = {
		from: target('/tasks?view=open'),
		to: to === null ? null : target(to),
		willUnload: to === null,
		cancel
	} as unknown as BeforeNavigate;
	for (const callback of callbacks) callback(navigation);
	return cancel;
}

describe('guardUnsaved', () => {
	beforeEach(() => {
		callbacks.length = 0;
		confirm.mockReset().mockReturnValue(false);
	});

	it('does not ask without changes', () => {
		guardUnsaved(() => false);
		expect(leave('/goals')).not.toHaveBeenCalled();
		expect(confirm).not.toHaveBeenCalled();
	});

	it('stays on the page when leaving is refused', () => {
		guardUnsaved(() => true);
		expect(leave('/goals')).toHaveBeenCalled();
	});

	it('leaves when that is confirmed', () => {
		confirm.mockReturnValue(true);
		guardUnsaved(() => true);
		expect(leave('/goals')).not.toHaveBeenCalled();
	});

	it('does not ask when only the query changes, because the page stays', () => {
		guardUnsaved(() => true);
		expect(leave('/tasks?view=archived')).not.toHaveBeenCalled();
		expect(confirm).not.toHaveBeenCalled();
	});

	it('lets the browser ask when the whole page goes away', () => {
		guardUnsaved(() => true);
		expect(leave(null)).toHaveBeenCalled();
		expect(confirm).not.toHaveBeenCalled();
	});

	it('asks once for several forms, and again for the next navigation', () => {
		guardUnsaved(() => true);
		guardUnsaved(() => true);
		leave('/goals');
		expect(confirm).toHaveBeenCalledTimes(1);
		leave('/goals');
		expect(confirm).toHaveBeenCalledTimes(2);
	});
});
