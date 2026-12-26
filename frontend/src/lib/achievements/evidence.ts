import type { EvidenceLink } from '#lib/api/achievements.js';

export const MAX_LINKS = 10;
const MAX_ADDRESS = 2000;

/** Follows the check of the server. Undefined for anything but a http or https address. */
export function linkHref(url: string): string | undefined {
	if (url.length > MAX_ADDRESS || /[\s\\]/.test(url)) return;
	const [, host] = /^https?:\/\/([^/?#]+)/i.exec(url) ?? [];
	// No user name or password, so that no credentials are stored.
	return host && !host.includes('@') && URL.canParse(url) ? url : undefined;
}

const hasScheme = (address: string) => /^[a-z][a-z\d+.-]*:/i.test(address);

/** Whether only the length is in the way. The server refuses it as well. */
export function isTooLong(text: string): boolean {
	const address = text.trim();
	return (hasScheme(address) ? address : `https://${address}`).length > MAX_ADDRESS;
}

/** What was typed as a full address. Someone who copies "github.com/me" means https. */
export function webAddress(text: string): string | undefined {
	const address = text.trim();
	if (hasScheme(address)) return linkHref(address);
	return /^[^/?#]+\.[^/?#]/.test(address) ? linkHref(`https://${address}`) : undefined;
}

export function siteName(url: string): string {
	return URL.canParse(url) ? new URL(url).hostname.replace(/^www\./, '') : url;
}

/** Undefined when the address cannot be used. */
export function newLink({ label, url }: EvidenceLink): EvidenceLink | undefined {
	const address = webAddress(url);
	return address
		? { label: label.trim() || siteName(address).slice(0, 100), url: address }
		: undefined;
}

/** A link and where it was on screen. The list may have changed on another device since then. */
export type Place = { link: EvidenceLink; index: number };

function find(list: readonly EvidenceLink[], { link, index }: Place): number {
	const isSame = (one?: EvidenceLink) => one?.label === link.label && one.url === link.url;
	return isSame(list[index]) ? index : list.findIndex(isSame);
}

/** Undefined when the list is full. */
export function addLink(list: readonly EvidenceLink[], link: EvidenceLink) {
	return list.length < MAX_LINKS ? [...list, link] : undefined;
}

/** The changes below return undefined when the link is no longer in the list. */
export function replaceLink(list: readonly EvidenceLink[], place: Place, link: EvidenceLink) {
	const at = find(list, place);
	return at < 0 ? undefined : list.with(at, link);
}

export function removeLink(list: readonly EvidenceLink[], place: Place) {
	const at = find(list, place);
	return at < 0 ? undefined : list.toSpliced(at, 1);
}

export function moveLink(list: readonly EvidenceLink[], place: Place, by: number) {
	const at = find(list, place);
	if (at < 0) return undefined;
	const to = Math.min(Math.max(at + by, 0), list.length - 1);
	return list.toSpliced(at, 1).toSpliced(to, 0, list[at]);
}

/** Links have no id. The key stays with a link that moves, and is different for equal links. */
export function withKeys(list: readonly EvidenceLink[]) {
	const seen: Record<string, number> = {};
	return list.map((link, index) => {
		const text = JSON.stringify([link.label, link.url]);
		seen[text] = (seen[text] ?? 0) + 1;
		return { link, index, key: `${seen[text]} ${text}` };
	});
}
