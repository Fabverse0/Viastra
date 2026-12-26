<script lang="ts">
	import { patchAchievement, type Achievement } from '#lib/api/achievements.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import { Action, refreshAll } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';

	let {
		achievement,
		field,
		accept
	}: {
		achievement: Achievement;
		field: 'inCv' | 'inPortfolio';
		/** Shows the answer of the server. */
		accept: (answer: Achievement) => void;
	} = $props();

	const action = new Action();
	/** What was chosen, until the server has answered. */
	let wanted = $state<boolean>();
	const on = $derived(wanted ?? achievement[field]);

	async function mark(next: boolean) {
		if (action.pending) return;
		const { id, title } = achievement;
		const name = field;
		wanted = next;
		await action.run(
			async () => {
				try {
					accept(await patchAchievement(id, { [name]: next }));
				} finally {
					wanted = undefined;
				}
			},
			() => {
				const text =
					name === 'inCv'
						? next
							? m.achievement_cv_on
							: m.achievement_cv_off
						: next
							? m.achievement_portfolio_on
							: m.achievement_portfolio_off;
				toast.show({
					text: text({ title }),
					undo: async () => {
						accept(await patchAchievement(id, { [name]: !next }));
						await refreshAll();
					}
				});
			}
		);
	}
</script>

<div class="min-w-0">
	<label class="choice">
		<input
			type="checkbox"
			aria-disabled={action.pending}
			onclick={(event) => {
				if (action.pending) event.preventDefault();
			}}
			bind:checked={() => on, (next) => void mark(next)}
		/>
		<span>
			{field === 'inCv' ? m.achievement_in_cv() : m.achievement_in_portfolio()}<span
				class="sr-only"
			>
				: {achievement.title}
			</span>
		</span>
	</label>
	<ErrorNote error={action.error} />
</div>
