<script lang="ts">
	import type { Goal } from '#lib/api/goals.js';
	import type { LinkedGoal } from '#lib/api/manifesting.js';
	import { formatNumber } from '#lib/numbers.js';
	import { m } from '#lib/paraglide/messages.js';
	import { goalName } from '#lib/vision/describe.js';
	import { parsePrice, webAddress, type WishForm } from '#lib/vision/form.js';
	import { validity } from '#lib/vision/validity.js';
	import { rewardChoices } from '#lib/vision/wish.js';

	let {
		form = $bindable(),
		goals,
		linked = null
	}: {
		form: WishForm;
		goals: Goal[];
		/** The goal that is linked now. It can be chosen whatever became of it. */
		linked?: LinkedGoal | null;
	} = $props();

	const id = $props.id();
	const choices = $derived(rewardChoices(goals, linked));
	const price = $derived(parsePrice(form.price));
	const readAs = $derived(price ? formatNumber(price) : '');
</script>

<div class="space-y-4">
	<div>
		<label for="{id}-title" class="mb-1.5 block text-sm font-semibold">{m.task_title()}</label>
		<input
			id="{id}-title"
			class="field"
			bind:value={form.title}
			required
			maxlength="200"
			autocomplete="off"
		/>
	</div>
	<div>
		<label for="{id}-price" class="mb-1.5 block text-sm font-semibold">{m.wish_price()}</label>
		<input
			id="{id}-price"
			class="field tabular-nums"
			inputmode="decimal"
			bind:value={form.price}
			autocomplete="off"
			aria-describedby="{id}-read"
			{@attach validity(price === undefined ? m.wish_error_price() : '')}
		/>
		<p id="{id}-read" class="mt-1 text-caption text-ink-soft tabular-nums">
			{#if readAs && readAs !== form.price.trim()}{m.wish_price_read({ price: readAs })}{/if}
		</p>
	</div>
	<div>
		<label for="{id}-url" class="mb-1.5 block text-sm font-semibold">{m.wish_link()}</label>
		<input
			id="{id}-url"
			class="field"
			inputmode="url"
			bind:value={form.url}
			autocomplete="off"
			autocapitalize="none"
			spellcheck="false"
			{@attach validity(webAddress(form.url) === undefined ? m.vision_error_address() : '')}
		/>
	</div>
	{#if choices.length > 0}
		<div>
			<label for="{id}-reward" class="mb-1.5 block text-sm font-semibold">{m.wish_reward()}</label>
			<select
				id="{id}-reward"
				class="field"
				bind:value={form.rewardGoalId}
				aria-describedby="{id}-reward-hint"
			>
				<option value="">{m.wish_reward_none()}</option>
				{#each choices as goal (goal.id)}
					<option value={goal.id}>{goalName(goal)}</option>
				{/each}
			</select>
			<p id="{id}-reward-hint" class="mt-1 text-caption text-ink-soft">{m.wish_reward_hint()}</p>
		</div>
	{/if}
	<div>
		<label for="{id}-description" class="mb-1.5 block text-sm font-semibold">
			{m.vision_description()}
		</label>
		<textarea
			id="{id}-description"
			class="field"
			rows="4"
			maxlength="10000"
			bind:value={form.description}></textarea>
	</div>
</div>
