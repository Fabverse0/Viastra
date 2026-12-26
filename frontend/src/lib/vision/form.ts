import type {
	Affirmation,
	AffirmationInput,
	CreateVisionItemInput,
	CreateWishInput,
	PatchVisionItemInput,
	PatchWishInput,
	VisionItem,
	Wish
} from '#lib/api/manifesting.js';
import { formatNumber } from '#lib/numbers.js';

const HIGHEST_PRICE = 999_999_999_999.99;
const LONGEST_ADDRESS = 2000;

/** A textarea writes every line break as \n, also in text that was stored with \r\n. */
const lines = (text: string) => text.replace(/\r\n?/g, '\n');

/**
 * Null when empty, undefined when it is not a price. A price has at most two decimals, so a
 * separator before three digits always groups them: "15.000" is fifteen thousand in any language.
 */
export function parsePrice(text: string): number | null | undefined {
	const typed = text.trim().replace(/^rp\.?\s*/i, '');
	if (!typed) return null;
	const grouped = /^([1-9]\d{0,2}(?:([.,])\d{3})(?:\2\d{3})*)(?:(?!\2)[.,](\d{1,2}))?$/.exec(typed);
	const plain = /^(\d+)(?:[.,](\d{1,2}))?$/.exec(typed);
	const [whole, decimals] = grouped ? [grouped[1], grouped[3]] : [plain?.[1], plain?.[2]];
	if (whole === undefined) return undefined;
	const price = Number(`${whole.replace(/[.,]/g, '')}.${decimals ?? 0}`);
	return price > 0 && price <= HIGHEST_PRICE ? price : undefined;
}

/**
 * A browser opens "promo-50%-off", but the backend only takes a percent sign that is written as %25.
 * It does not mind one in the query, so that part stays as it was stored.
 */
function encodePercents(address: string): string {
	return address.replace(/^[^?#]*|#.*$/g, (part) => part.replace(/%(?![\da-f]{2})/gi, '%25'));
}

/** Null when empty, undefined when the backend would refuse it. "toko.com/a" gets https:// first. */
export function webAddress(text: string): string | null | undefined {
	const typed = text.trim();
	if (!typed) return null;
	const complete = /^https?:\/\//i.test(typed);
	const address = encodePercents(complete ? typed : `https://${typed}`);
	if (/\s/.test(typed) || !URL.canParse(address)) return undefined;
	if ([...address].length > LONGEST_ADDRESS) return undefined;
	const { hostname, username, password } = new URL(address);
	if (username || password || (!complete && !hostname.includes('.'))) return undefined;
	return address;
}

export type WishForm = {
	title: string;
	/** As it was typed, because a number field reads "15.000" as fifteen. */
	price: string;
	url: string;
	/** Empty when it is not a reward. */
	rewardGoalId: string;
	description: string;
};

export function emptyWishForm(): WishForm {
	return { title: '', price: '', url: '', rewardGoalId: '', description: '' };
}

export function wishForm(wish: Wish): WishForm {
	return {
		title: wish.title,
		price: wish.estimatedPrice === null ? '' : formatNumber(wish.estimatedPrice),
		url: wish.url ?? '',
		rewardGoalId: wish.rewardGoal?.id ?? '',
		description: lines(wish.description)
	};
}

/** What cannot be read is sent as something that the backend refuses, never as an empty field. */
export function newWish(form: WishForm): Required<CreateWishInput> {
	const price = parsePrice(form.price);
	const url = webAddress(form.url);
	return {
		title: form.title.trim(),
		description: form.description,
		url: url === undefined ? form.url : url,
		estimatedPrice: price === undefined ? -1 : price,
		rewardGoalId: form.rewardGoalId || null
	};
}

/** Returns only the fields that differ, so that nothing changed elsewhere is overwritten. */
export function wishChanges(wish: Wish, form: WishForm): PatchWishInput {
	const { title, description, url, estimatedPrice, rewardGoalId } = newWish(form);
	return {
		...(title !== wish.title && { title }),
		...(lines(description) !== lines(wish.description) && { description }),
		...(url !== wish.url && { url }),
		...(estimatedPrice !== wish.estimatedPrice && { estimatedPrice }),
		...(rewardGoalId !== (wish.rewardGoal?.id ?? null) && { rewardGoalId })
	};
}

export type VisionForm = {
	title: string;
	imageUrl: string;
	/** Empty without an area. */
	areaId: string;
	description: string;
};

export function emptyVisionForm(): VisionForm {
	return { title: '', imageUrl: '', areaId: '', description: '' };
}

export function visionForm({ title, imageUrl, areaId, description }: VisionItem): VisionForm {
	return {
		title,
		imageUrl: imageUrl ?? '',
		areaId: areaId ?? '',
		description: lines(description)
	};
}

export function newVisionItem(form: VisionForm): Required<CreateVisionItemInput> {
	const imageUrl = webAddress(form.imageUrl);
	return {
		title: form.title.trim(),
		description: form.description,
		areaId: form.areaId || null,
		imageUrl: imageUrl === undefined ? form.imageUrl : imageUrl
	};
}

export function visionChanges(item: VisionItem, form: VisionForm): PatchVisionItemInput {
	const { title, description, areaId, imageUrl } = newVisionItem(form);
	return {
		...(title !== item.title && { title }),
		...(lines(description) !== lines(item.description) && { description }),
		...(areaId !== item.areaId && { areaId }),
		...(imageUrl !== item.imageUrl && { imageUrl })
	};
}

export type AffirmationForm = { content: string };

export function affirmationForm({ content }: Affirmation): AffirmationForm {
	return { content: lines(content) };
}

export function affirmationChanges(
	stored: Affirmation,
	form: AffirmationForm
): Partial<AffirmationInput> {
	const content = form.content.trim();
	return content === lines(stored.content) ? {} : { content };
}

/** Whether something was typed in a form for a new item. */
export function isTouched<Form extends Record<string, unknown>>(form: Form, blank: Form): boolean {
	return Object.keys(blank).some((field) => form[field] !== blank[field]);
}
