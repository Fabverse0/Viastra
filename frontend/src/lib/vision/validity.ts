/** The browser shows the text at the field and does not send the form while it is not empty. */
export function validity(problem: string) {
	return (field: HTMLInputElement | HTMLTextAreaElement) => field.setCustomValidity(problem);
}
