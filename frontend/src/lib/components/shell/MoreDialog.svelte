<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { currentState } from './current.js';
	import { more } from './places.js';

	let { open = $bindable(false) }: { open?: boolean } = $props();
</script>

<Dialog bind:open title={m.nav_more()}>
	{#snippet children(close)}
		<nav aria-label={m.nav_more()}>
			<ul>
				{#each more as { route, label, icon: Icon } (route)}
					<li>
						<a
							href={resolve(route)}
							aria-current={currentState(route, page.route.id)}
							onclick={close}
						>
							<Icon weight="bold" size="1.5rem" aria-hidden="true" />
							{label()}
						</a>
					</li>
				{/each}
			</ul>
		</nav>
	{/snippet}
</Dialog>

<style>
	a {
		display: flex;
		align-items: center;
		gap: 0.875rem;
		min-height: 3.5rem;
		margin-inline: -0.5rem;
		padding: 0.5rem 0.75rem;
		border-radius: var(--radius-block);
		font-size: 1.0625rem;
		font-weight: 600;
	}
	a:active {
		background: var(--color-wash);
	}
	a[aria-current] {
		background: var(--color-ink);
		color: var(--color-on-ink);
	}
	@media (hover: hover) and (pointer: fine) {
		a:not([aria-current]):hover {
			background: var(--color-wash);
		}
	}
</style>
