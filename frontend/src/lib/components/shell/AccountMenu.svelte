<script lang="ts">
	import type { User } from '#lib/api/auth.js';
	import LanguageSwitch from '#lib/components/LanguageSwitch.svelte';
	import SignOutButton from '#lib/components/SignOutButton.svelte';
	import { m } from '#lib/paraglide/messages.js';

	let { user }: { user: User } = $props();

	const id = $props.id();
	const name = $derived(user.name.trim() || user.email);
	const initial = $derived([...name][0]?.toLocaleUpperCase());
</script>

<button type="button" class="icon-button" popovertarget={id} aria-label={m.shell_account({ name })}>
	<span class="initial" aria-hidden="true">{initial}</span>
</button>
<!-- The browser closes it on Escape and on a click outside, and gives the focus back. -->
<div {id} popover="auto" class="menu" role="group" aria-label={m.shell_account({ name })}>
	<p class="text-heading wrap-anywhere">{name}</p>
	<p class="mb-4 text-caption wrap-anywhere text-ink-soft">{user.email}</p>
	<div class="flex flex-col items-stretch gap-2 [&_.button]:w-full">
		<LanguageSwitch />
		<SignOutButton />
	</div>
</div>

<style>
	.initial {
		display: grid;
		place-items: center;
		width: 2.5rem;
		height: 2.5rem;
		border-radius: 50%;
		background: var(--color-ink);
		color: var(--color-on-ink);
		font-size: 1rem;
		font-weight: 700;
	}
	.menu {
		position: fixed;
		inset: 5.25rem 2rem auto auto;
		width: min(18rem, calc(100% - 4rem));
		max-height: calc(100dvh - 7rem);
		margin: 0;
		padding: 1.25rem;
		border: 0;
		border-radius: var(--radius-card);
		background: var(--color-sheet);
		color: var(--color-ink);
		box-shadow: 0 30px 60px -24px #00000080;
		overflow-y: auto;
	}
</style>
