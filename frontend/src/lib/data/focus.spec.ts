import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { rememberFocus } from './focus';

/** Just enough of an element. One that was removed or disabled does not take focus. */
class FakeElement {
	focusable = true;
	isConnected = true;
	heading?: FakeElement;
	attributes: Record<string, string> = {};
	focus() {
		if (this.focusable) page.activeElement = this;
	}
	setAttribute(name: string, value: string) {
		this.attributes[name] = value;
	}
	closest() {
		return this.heading ? { querySelector: () => this.heading } : null;
	}
}

const body = new FakeElement();
let page: { body: FakeElement; activeElement: FakeElement; getElementById: () => FakeElement };
let content: FakeElement;
let button: FakeElement;

beforeEach(() => {
	content = new FakeElement();
	button = new FakeElement();
	button.heading = new FakeElement();
	page = { body, activeElement: button, getElementById: () => content };
	vi.stubGlobal('document', page);
	vi.stubGlobal('HTMLElement', FakeElement);
});
afterEach(() => vi.unstubAllGlobals());

const lose = () => {
	button.focusable = false;
	page.activeElement = body;
};

it('returns focus to the control', async () => {
	const restore = rememberFocus();
	page.activeElement = body;
	await restore();
	expect(page.activeElement).toBe(button);
});

it('goes to the heading of the section when the control is gone', async () => {
	const restore = rememberFocus();
	lose();
	await restore();
	expect(page.activeElement).toBe(button.heading);
	expect(button.heading?.attributes.tabindex).toBe('-1');
});

it('goes to the content without such a heading', async () => {
	button.heading = undefined;
	const restore = rememberFocus();
	lose();
	await restore();
	expect(page.activeElement).toBe(content);
});

it('prefers what comes next in a list', async () => {
	const row = new FakeElement();
	const restore = rememberFocus(() => row as unknown as HTMLElement);
	lose();
	await restore();
	expect(page.activeElement).toBe(row);
	expect(row.attributes).toEqual({});
});

it('leaves focus alone that has moved on', async () => {
	const restore = rememberFocus();
	page.activeElement = content;
	await restore();
	expect(page.activeElement).toBe(content);
});
