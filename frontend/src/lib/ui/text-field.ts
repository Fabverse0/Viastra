const textless = [
	'button',
	'checkbox',
	'color',
	'file',
	'image',
	'radio',
	'range',
	'reset',
	'submit'
];

/** Whether the browser has its own undo here, so that Ctrl+Z must not do anything else. */
export function isTextField(element: Element | null): boolean {
	if (!element) return false;
	if (element instanceof HTMLInputElement) return !textless.includes(element.type);
	return (
		element instanceof HTMLTextAreaElement ||
		(element instanceof HTMLElement && element.isContentEditable)
	);
}
