<script lang="ts">
	import ArrowSquareOutIcon from 'phosphor-svelte/lib/ArrowSquareOutIcon';
	import LockSimpleIcon from 'phosphor-svelte/lib/LockSimpleIcon';
	import { resolve } from '$app/paths';
	import { getTodayLog } from '#lib/api/dailylog.js';
	import { listGoals } from '#lib/api/goals.js';
	import { getLinks } from '#lib/api/links.js';
	import { getWish, patchWish, type LinkedGoal, type Wish } from '#lib/api/manifesting.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import NoteLinks from '#lib/components/notes/NoteLinks.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import Ring from '#lib/components/ui/Ring.svelte';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { listAllAreas } from '#lib/goals/areas.js';
	import { describeProgress } from '#lib/goals/describe.js';
	import Markdown from '#lib/markdown/Markdown.svelte';
	import { formatNumber } from '#lib/numbers.js';
	import { m } from '#lib/paraglide/messages.js';
	import { fulfilledDay, goalName, siteOf } from '#lib/vision/describe.js';
	import { fulfil } from '#lib/vision/change.js';
	import { isBare, wishState } from '#lib/vision/wish.js';
	import VisionError from './VisionError.svelte';
	import WishEditor from './WishEditor.svelte';
	import WishPromote from './WishPromote.svelte';

	let { id, timeZone }: { id: string; timeZone: string } = $props();

	const detail = useResource(async (signal) => {
		const [wish, { goals }, areas, { date }] = await Promise.all([
			getWish(id, { signal }),
			listGoals({}, { signal }),
			listAllAreas({ signal }),
			getTodayLog({ signal })
		]);
		return { wish, goals, areas, today: date };
	});
	const links = useResource((signal) => getLinks('wishlist_item', id, { signal }));

	const action = new Action();
	let editing = $state(false);

	/** Shows the answer right away, because loading the wish again may fail. */
	function accept(wish: Wish) {
		if (detail.data) detail.data = { ...detail.data, wish };
	}

	function restore() {
		void action.run(async () => accept(await patchWish(id, { archived: false })));
	}
</script>

{#snippet goalLink(goal: LinkedGoal)}
	<a
		class="inline-flex min-h-11 items-center wrap-anywhere underline underline-offset-4"
		href={resolve('/(app)/goals/[id]', { id: goal.id })}
	>
		{goalName(goal)}
	</a>
{/snippet}

<PageHeader title={detail.data?.wish.title ?? m.wish_detail_title()}>
	{#snippet actions()}
		{#if detail.data}
			<WishEditor wish={detail.data.wish} goals={detail.data.goals} bind:open={editing} {accept} />
		{/if}
	{/snippet}
</PageHeader>
<Loadable resource={detail}>
	{#snippet children({ wish, goals, areas, today }: Loaded<typeof detail>)}
		{const state = $derived(wishState(wish))}
		{const goal = $derived(goals.find((one) => one.id === wish.rewardGoal?.id))}
		{const active = $derived(wish.archivedAt === null)}
		<div class="grid items-start gap-3.5 md:grid-cols-12">
			<section class="card md:col-span-5">
				<h2 class="sr-only">{m.wish_state()}</h2>
				{#if state === 'locked' && goal}
					<div class="mb-5 grid justify-items-center">
						<Ring progress={goal.progress} label={describeProgress(goal)} />
					</div>
				{/if}
				<div role="status">
					<p class="flex items-center gap-2 text-group">
						{#if state === 'locked'}
							<LockSimpleIcon weight="bold" size="1.25rem" aria-hidden="true" />
							{m.wish_locked()}
						{:else if wish.fulfilledAt !== null}
							{m.wish_fulfilled_on({ date: fulfilledDay(wish.fulfilledAt, timeZone) })}
						{:else}
							{m.wish_open()}
						{/if}
					</p>
					{#if state === 'locked' && wish.rewardGoal}
						<p class="mt-1 wrap-anywhere text-ink-soft">
							{wish.rewardGoal.status === 'cancelled'
								? m.wish_locked_cancelled({ goal: wish.rewardGoal.title })
								: m.wish_locked_text({ goal: wish.rewardGoal.title })}
						</p>
					{:else if state === 'open'}
						<p class="mt-1 wrap-anywhere text-ink-soft">
							{wish.rewardGoal
								? m.wish_opened_text({ goal: wish.rewardGoal.title })
								: m.wish_open_text()}
						</p>
					{/if}
				</div>
				{#if !active}<p class="mt-3">{m.vision_archived()}</p>{/if}

				<dl class="mt-4 grid gap-y-3">
					{#if wish.estimatedPrice !== null}
						<div>
							<dt class="text-caption text-ink-soft">{m.wish_price()}</dt>
							<dd class="text-group wrap-anywhere tabular-nums">
								{formatNumber(wish.estimatedPrice)}
							</dd>
						</div>
					{/if}
					{#if wish.rewardGoal}
						<div>
							<dt class="text-caption text-ink-soft">{m.wish_reward()}</dt>
							<dd>{@render goalLink(wish.rewardGoal)}</dd>
						</div>
					{/if}
					{#if wish.promotedGoal}
						<div>
							<dt class="text-caption text-ink-soft">{m.wish_promoted()}</dt>
							<dd>{@render goalLink(wish.promotedGoal)}</dd>
						</div>
					{/if}
				</dl>

				<div class="mt-4 flex flex-wrap gap-2">
					{#if !active}
						<button type="button" class="button" aria-disabled={action.pending} onclick={restore}>
							{m.restore()}
						</button>
					{:else if state === 'open'}
						<button
							type="button"
							class="button-solid"
							aria-disabled={action.pending}
							onclick={() => void fulfil(action, wish, true, accept, timeZone)}
						>
							{m.wish_fulfil()}
						</button>
					{:else if state === 'fulfilled'}
						<button
							type="button"
							class="button"
							aria-disabled={action.pending}
							onclick={() => void fulfil(action, wish, false, accept, timeZone)}
						>
							{m.wish_unfulfil()}
						</button>
					{/if}
					{#if wish.url !== null}
						<!-- eslint-disable svelte/no-navigation-without-resolve -- Another site. -->
						<a
							class="button wrap-anywhere"
							href={wish.url}
							target="_blank"
							rel="noopener noreferrer"
						>
							{m.wish_open_link({ site: siteOf(wish.url) })}
							<ArrowSquareOutIcon
								weight="bold"
								size="1.125rem"
								class="shrink-0"
								aria-hidden="true"
							/>
						</a>
						<!-- eslint-enable svelte/no-navigation-without-resolve -->
					{/if}
					{#if active && state !== 'fulfilled' && !wish.promotedGoal}
						<WishPromote {wish} {areas} {today} {accept} />
					{/if}
				</div>
				<VisionError error={action.error} />
			</section>
			<div class="grid min-w-0 gap-3.5 md:col-span-7">
				{#if wish.description.trim()}
					<section class="card">
						<h2 class="mb-2 text-heading">{m.vision_description_heading()}</h2>
						<Markdown source={wish.description} />
					</section>
				{:else if isBare(wish) && active && state === 'open'}
					<div class="card">
						<EmptyState text={m.wish_bare_text()}>
							<button type="button" class="button" onclick={() => (editing = true)}>
								{m.wish_complete()}
							</button>
						</EmptyState>
					</div>
				{/if}
				<Loadable resource={links}>
					{#snippet children(data: Loaded<typeof links>)}
						<NoteLinks {data} outgoing={false} />
					{/snippet}
				</Loadable>
			</div>
		</div>
	{/snippet}
</Loadable>
