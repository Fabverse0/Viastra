<script lang="ts">
	import CheckIcon from 'phosphor-svelte/lib/CheckIcon';
	import type { AreaColor } from '#lib/api/areas.js';
	import { areaTones } from '#lib/areas/look.js';

	let {
		checked,
		label,
		color = 'gray',
		disabled = false,
		onchange
	}: {
		checked: boolean;
		/** Read out instead of shown, so name the task. */
		label: string;
		/** The colour of the task's area. */
		color?: AreaColor;
		disabled?: boolean;
		/** The tick shows the new state while this runs, and then follows `checked` again. */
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

<label class="tick" style:--strong={areaTones[color].strong} style:--soft={areaTones[color].soft}>
	<input type="checkbox" class="sr-only" {checked} {disabled} onchange={change} />
	<span class="box"><CheckIcon weight="bold" size="1.25rem" aria-hidden="true" /></span>
	<span class="sr-only">{label}</span>
</label>

<style>
	.tick {
		--edge: var(--strong);
		position: relative;
		display: grid;
		flex: none;
		place-items: center;
		width: 3rem;
		height: 3rem;
		cursor: pointer;
	}
	/* Some of the strong colours are too dark for an edge on black. */
	:global(.card-ink) .tick {
		--edge: var(--soft);
	}
	.box {
		display: grid;
		place-items: center;
		width: 2.25rem;
		height: 2.25rem;
		border: 2.5px solid var(--edge);
		border-radius: var(--radius-tick);
		color: var(--color-on-ink);
		transition:
			background-color 150ms,
			transform 120ms var(--ease-enter);
	}
	.box > :global(svg) {
		opacity: 0;
		transition: opacity 150ms;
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
	.tick:has(:disabled) {
		cursor: not-allowed;
	}
	.tick:active:not(:has(:disabled)) .box {
		transform: scale(0.94);
	}
	@media (hover: hover) and (pointer: fine) {
		.tick:hover:not(:has(:disabled)) .box {
			transform: scale(1.06);
		}
	}
</style>
