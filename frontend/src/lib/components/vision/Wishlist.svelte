<script lang="ts">
	import { resolve } from '$app/paths';
	import { listGoals } from '#lib/api/goals.js';
	import { createWish, listWishlist, patchWish, type Wish } from '#lib/api/manifesting.js';
	import Loadable from '#lib/components/Loadable.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import EmptyState from '#lib/components/ui/EmptyState.svelte';
	import { Action, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { guardUnsaved } from '#lib/data/unsaved.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import { fulfil } from '#lib/vision/change.js';
	import { describeWish } from '#lib/vision/describe.js';
	import { emptyWishForm, isTouched, newWish } from '#lib/vision/form.js';
	import { groupWishes, nearestReward, type WishState } from '#lib/vision/wish.js';
	import Archive from './Archive.svelte';
	import NearestReward from './NearestReward.svelte';
	import VisionError from './VisionError.svelte';
	import WishFields from './WishFields.svelte';
	import WishRow from './WishRow.svelte';

	let { adding = $bindable(false), timeZone }: { adding?: boolean; timeZone: string } = $props();

	const headings: Record<WishState, () => string> = {
		open: m.wish_group_open,
		locked: m.wish_group_locked,
		fulfilled: m.wish_group_fulfilled
	};

	const list = useResource(async (signal) => {
		const [{ items }, { goals }] = await Promise.all([
			listWishlist({}, { signal }),
			listGoals({}, { signal })
		]);
		return { items, goals };
	});

	const action = new Action();
	/** The last tick that failed. */
	let refused = $state.raw<{ title: string; error: unknown }>();
	// Outside the dialog, so that closing it does not lose what was typed.
	let form = $state(emptyWishForm());
	guardUnsaved(() => isTouched(form, emptyWishForm()));

	/** Shows the answer right away, because loading the list again may fail. */
	function accept(answer: Wish) {
		if (!list.data) return;
		const items = list.data.items.map((wish) => (wish.id === answer.id ? answer : wish));
		list.data = { ...list.data, items };
	}

	async function tick(action: Action, wish: Wish, fulfilled: boolean) {
		refused = undefined;
		await fulfil(action, wish, fulfilled, accept, timeZone);
		if (action.error !== undefined) refused = { title: wish.title, error: action.error };
	}

	async function add(event: SubmitEvent) {
		event.preventDefault();
		await action.run(
			() => createWish(newWish(form)),
			(added) => {
				if (list.data) list.data = { ...list.data, items: [added, ...list.data.items] };
				form = emptyWishForm();
				adding = false;
				toast.show({ text: m.wish_added({ title: added.title }) });
			}
		);
	}
</script>

<Loadable resource={list}>
	{#snippet children({ items, goals }: Loaded<typeof list>)}
		{const nearest = $derived(nearestReward(items, goals))}
		{const groups = $derived(
			Object.entries(groupWishes(items.filter(({ id }) => id !== nearest?.wish.id))).filter(
				([, wishes]) => wishes.length > 0
			) as [WishState, Wish[]][]
		)}
		<VisionError error={refused?.error} about={refused?.title} />
		<div class="grid gap-3.5" aria-busy={list.loading}>
			{#if nearest}<NearestReward {...nearest} />{/if}
			{#if items.length === 0}
				<div class="card">
					<EmptyState text={m.wish_empty()}>
						<button type="button" class="button" onclick={() => (adding = true)}>
							{m.wish_add()}
						</button>
					</EmptyState>
				</div>
			{:else if groups.length > 0}
				<div class={['card grid gap-x-10 gap-y-6', groups.length > 1 && 'md:grid-cols-2']}>
					{#each groups as [state, wishes] (state)}
						<section class="min-w-0">
							<h2 class="mb-1 text-heading">{headings[state]()}</h2>
							<ul>
								{#each wishes as wish (wish.id)}
									<WishRow
										{wish}
										goal={goals.find(({ id }) => id === wish.rewardGoal?.id)}
										{timeZone}
										onfulfil={tick}
									/>
								{/each}
							</ul>
						</section>
					{/each}
				</div>
			{/if}
		</div>
	{/snippet}
</Loadable>

<Archive
	load={async (signal: AbortSignal) => (await listWishlist({ archived: true }, { signal })).items}
	restore={(id: string) => patchWish(id, { archived: false })}
	name={({ title }: Wish) => title}
>
	{#snippet row(wish: Wish)}
		<a
			class="group block min-h-11 py-1"
			href={resolve('/(app)/vision/wishlist/[id]', { id: wish.id })}
		>
			<span class="block text-task underline-offset-4 pointer-fine:group-hover:underline">
				{wish.title}
			</span>
			<span class="block text-caption text-ink-soft">
				{describeWish(wish, undefined, timeZone)}
			</span>
		</a>
	{/snippet}
</Archive>

<Dialog bind:open={adding} title={m.wish_add()}>
	<form onsubmit={add}>
		<fieldset disabled={action.pending} class="min-w-0" data-autofocus>
			<WishFields bind:form goals={list.data?.goals ?? []} />
		</fieldset>
		<button class="button-solid mt-5 w-full" aria-disabled={action.pending}>
			{action.pending ? m.saving() : m.wish_add()}
		</button>
		<VisionError error={action.error} />
	</form>
</Dialog>
