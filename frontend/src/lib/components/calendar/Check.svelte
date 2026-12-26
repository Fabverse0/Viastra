<script lang="ts">
	import CheckIcon from 'phosphor-svelte/lib/CheckIcon';
	import type { AreaColor } from '#lib/api/areas.js';
	import { areaTones } from '#lib/areas/look.js';

	let {
		checked,
		label,
		color = 'gray',
		size = 'mark',
		onchange
	}: {
		checked: boolean;
		/** Read out instead of shown, so name the task. */
		label: string;
		color?: AreaColor;
		/** Tick is the one for a finger. These are for chips, blocks and the list beside the month. */
		size?: 'mark' | 'list';
		onchange: (checked: boolean) => unknown;
	} = $props();

	async function change(event: Event & { currentTarget: HTMLInputElement }) {
		const box = event.currentTarget;
		try {
			await onchange(box.checked);
		} finally {
			// The browser has already changed the box, also when saving failed.
			box.checked = checked;
		}
	}
</script>

<!-- data-still: pressing it never starts a drag. -->
<label class={['check', size]} style:--strong={areaTones[color].strong} data-still>
	<input type="checkbox" class="sr-only" {checked} onchange={change} />
	<span class="box"><CheckIcon weight="bold" aria-hidden="true" /></span>
	<span class="sr-only">{label}</span>
</label>

<style>
	.check {
		position: relative;
		display: grid;
		flex: none;
		place-items: center;
		cursor: pointer;
	}
	/* Larger to hit than to look at. */
	.check::after {
		content: '';
		position: absolute;
		inset: -0.5rem -0.375rem -0.5rem -0.5rem;
	}
	.box {
		display: grid;
		place-items: center;
		width: 1rem;
		height: 1rem;
		border: 2px solid var(--strong);
		border-radius: 0.3125rem;
		color: var(--color-check);
		transition: background-color 150ms;
	}
	.list {
		width: 2.125rem;
		height: 2.75rem;
	}
	.list::after {
		content: none;
	}
	.list .box {
		width: 1.625rem;
		height: 1.625rem;
		border-radius: 0.5625rem;
	}
	.box > :global(svg) {
		width: 0.6875rem;
		height: 0.6875rem;
		opacity: 0;
		transition: opacity 150ms;
	}
	.list .box > :global(svg) {
		width: 1rem;
		height: 1rem;
	}
	input:checked + .box {
		background: var(--strong);
	}
	input:checked + .box > :global(svg) {
		opacity: 1;
	}
	input:focus-visible + .box {
		outline: 3px solid var(--color-focus-ring);
		outline-offset: 2px;
	}
	@media (hover: hover) and (pointer: fine) {
		.check:hover input:not(:checked) + .box {
			background: var(--color-raise);
		}
	}
</style>
