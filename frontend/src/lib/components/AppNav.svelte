<script lang="ts">
	import { onDestroy, type Snippet } from 'svelte';
	import BellIcon from 'phosphor-svelte/lib/BellIcon';
	import DotsThreeIcon from 'phosphor-svelte/lib/DotsThreeIcon';
	import MagnifyingGlassIcon from 'phosphor-svelte/lib/MagnifyingGlassIcon';
	import PencilSimpleLineIcon from 'phosphor-svelte/lib/PencilSimpleLineIcon';
	import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import type { User } from '#lib/api/auth.js';
	import { refreshAll, useResource } from '#lib/data/resource.svelte.js';
	import { watchDay } from '#lib/data/watch-day.js';
	import { m } from '#lib/paraglide/messages.js';
	import SearchBox from '#lib/search/SearchBox.svelte';
	import { toast } from '#lib/ui/toast.svelte.js';
	import AccountMenu from './shell/AccountMenu.svelte';
	import type { AddKind } from './shell/add.js';
	import AddDialog from './shell/AddDialog.svelte';
	import { loadAttention } from './shell/attention.js';
	import AttentionDialog from './shell/AttentionDialog.svelte';
	import { currentState } from './shell/current.js';
	import MoreDialog from './shell/MoreDialog.svelte';
	import OfflineNote from './shell/OfflineNote.svelte';
	import { calendar, more, pill, settings, tasks, today, type Place } from './shell/places.js';
	import Dialog from './ui/Dialog.svelte';

	let {
		wide,
		children
	}: {
		/** Whether there is room for the laptop layout. */
		wide: boolean;
		children: Snippet;
	} = $props();

	const attention = useResource(loadAttention);
	const waiting = $derived.by(() => {
		const { late, inbox, proposals } = attention.data ?? { late: [], inbox: 0, proposals: 0 };
		return late.length + inbox + proposals;
	});
	const user = $derived(page.data.user as User);

	let searching = $state(false);
	let attending = $state(false);
	let showingMore = $state(false);
	let adding = $state(false);
	let addKind = $state<AddKind>('task');

	// Every page may show today, so all of them follow when the day changes at 03:00.
	$effect(() =>
		watchDay(
			user.timeZone,
			() => attention.data?.date,
			() => void refreshAll()
		)
	);

	// A message may name a task, and the login page is for everyone.
	onDestroy(toast.hide);

	const marked = (place: Place) => currentState(place.route, page.route.id);

	function add(kind: AddKind) {
		addKind = kind;
		adding = true;
	}

	function handleKey(event: KeyboardEvent) {
		if (event.key.toLowerCase() !== 'k' || !(event.ctrlKey || event.metaKey)) return;
		if (event.shiftKey || event.altKey) return;
		event.preventDefault();
		// Another dialog may hold text that is not saved yet.
		if (searching || !document.querySelector('dialog:modal')) searching = !searching;
	}
</script>

<svelte:window onkeydown={handleKey} />

{#snippet taskCount()}
	{#if attention.data?.openToday}
		<span class="count" aria-hidden="true">{attention.data.openToday}</span>
		<span class="sr-only">{m.shell_open_today({ count: attention.data.openToday })}</span>
	{/if}
{/snippet}

{#snippet bell()}
	<button
		type="button"
		class="icon-button"
		aria-label={waiting > 0 ? m.shell_attention_some() : m.shell_attention()}
		onclick={() => (attending = true)}
	>
		<BellIcon weight="bold" aria-hidden="true" />
		{#if waiting > 0}<span class="dot"></span>{/if}
	</button>
{/snippet}

<!-- What comes first on the screen comes first here, so the Tab key follows what is visible. -->
<div class="shell">
	{#if wide}
		<p class="brand">{m.app_name()}</p>
		<header class="bar">
			<nav aria-label={m.nav_label()} class="pill glass">
				<ul>
					{#each pill as place (place.route)}
						<li>
							<a href={resolve(place.route)} aria-current={marked(place)}>
								{place.label()}
								{#if place === tasks}{@render taskCount()}{/if}
							</a>
						</li>
					{/each}
				</ul>
			</nav>
			<div class="corner">
				{@render bell()}
				<AccountMenu {user} />
			</div>
		</header>
		<div class="dock on-panel" role="group" aria-label={m.shell_actions()}>
			<button type="button" aria-keyshortcuts="Control+K" onclick={() => (searching = true)}>
				<MagnifyingGlassIcon weight="bold" aria-hidden="true" />
				<span class="tip">{m.search_label()} <kbd>Ctrl K</kbd></span>
			</button>
			<button type="button" class="main" onclick={() => add('task')}>
				<PlusIcon weight="bold" aria-hidden="true" />
				<span class="tip">{m.shell_add_task()}</span>
			</button>
			<button type="button" onclick={() => add('inbox')}>
				<PencilSimpleLineIcon weight="bold" aria-hidden="true" />
				<span class="tip">{m.shell_capture()}</span>
			</button>
			<hr />
			<a href={resolve(settings.route)} aria-current={marked(settings)}>
				<settings.icon weight="bold" aria-hidden="true" />
				<span class="tip">{settings.label()}</span>
			</a>
		</div>
	{:else}
		<header class="corner">
			<button
				type="button"
				class="icon-button"
				aria-label={m.search_label()}
				onclick={() => (searching = true)}
			>
				<MagnifyingGlassIcon weight="bold" aria-hidden="true" />
			</button>
			{@render bell()}
		</header>
	{/if}

	<main id="content" tabindex="-1">
		<OfflineNote />
		{@render children()}
	</main>

	{#if !wide}
		<nav aria-label={m.nav_label()} class="bottom glass">
			<ul>
				<li>
					<a href={resolve(today.route)} aria-current={marked(today)}>
						<today.icon weight="bold" aria-hidden="true" />
						{today.label()}
					</a>
				</li>
				<li>
					<a href={resolve(calendar.route)} aria-current={marked(calendar)}>
						<calendar.icon weight="bold" aria-hidden="true" />
						{calendar.label()}
					</a>
				</li>
				<li>
					<button
						type="button"
						class="plus"
						aria-label={m.shell_add_task()}
						onclick={() => add('task')}
					>
						<PlusIcon weight="bold" aria-hidden="true" />
					</button>
				</li>
				<li>
					<a href={resolve(tasks.route)} aria-current={marked(tasks)}>
						<tasks.icon weight="bold" aria-hidden="true" />
						{tasks.label()}
						{@render taskCount()}
					</a>
				</li>
				<li>
					<button
						type="button"
						aria-haspopup="dialog"
						aria-current={more.some(marked) ? 'true' : undefined}
						onclick={() => (showingMore = true)}
					>
						<DotsThreeIcon weight="bold" aria-hidden="true" />
						{m.nav_more()}
					</button>
				</li>
			</ul>
		</nav>
		<MoreDialog bind:open={showingMore} />
	{/if}
</div>

<Dialog bind:open={searching} kind="panel" title={m.search_label()}>
	{#snippet children(close)}
		<SearchBox {attention} {close} />
	{/snippet}
</Dialog>
<AttentionDialog bind:open={attending} {attention} />
<AddDialog bind:open={adding} bind:kind={addKind} {attention} />

<style>
	.shell {
		position: relative;
		flex: 1;
		width: 100%;
	}
	/* No outline around the whole page after the skip link. The next Tab shows where one is. */
	main:focus {
		outline: none;
	}
	ul {
		display: flex;
	}
	.glass {
		background: var(--color-sheet);
	}
	@supports (backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px)) {
		.glass {
			background: var(--glass);
			-webkit-backdrop-filter: blur(14px) saturate(1.6);
			backdrop-filter: blur(14px) saturate(1.6);
		}
	}
	@media (prefers-reduced-transparency: reduce) {
		.glass {
			background: var(--color-sheet);
			-webkit-backdrop-filter: none;
			backdrop-filter: none;
		}
	}
	.dot {
		position: absolute;
		top: 20%;
		right: 22%;
		width: 21%;
		height: 21%;
		border-radius: 50%;
		background: var(--color-signal);
		box-shadow: 0 0 0 2px var(--color-sheet);
	}

	/* Phone. The buttons float, so that a title of any length flows around them. */
	header.corner {
		float: right;
		margin: calc(1.125rem + env(safe-area-inset-top)) 1rem 0.5rem 0.75rem;
	}
	.corner {
		display: flex;
		gap: 0.5rem;
	}
	main {
		padding: calc(1.375rem + env(safe-area-inset-top)) 1rem
			/* The last row can scroll out from under a message, which reaches 9.875rem. */
			calc(11rem + env(safe-area-inset-bottom));
	}
	.bottom {
		position: fixed;
		z-index: 20;
		right: calc(0.75rem + env(safe-area-inset-right));
		bottom: calc(0.875rem + env(safe-area-inset-bottom));
		left: calc(0.75rem + env(safe-area-inset-left));
		max-width: 30rem;
		margin-inline: auto;
		padding-inline: 0.3125rem;
		border-radius: 2.1875rem;
		box-shadow:
			inset 0 0 0 1px color-mix(in srgb, var(--color-edge) 85%, transparent),
			0 14px 30px -14px #00000059;
	}
	.bottom ul {
		display: grid;
		grid-template-columns: repeat(5, minmax(0, 1fr));
		align-items: center;
		min-height: 4.375rem;
	}
	.bottom li {
		display: grid;
	}
	.bottom :is(a, button:not(.plus)) {
		position: relative;
		display: grid;
		justify-items: center;
		gap: 0.1875rem;
		min-height: 3.75rem;
		padding: 0.5rem 0 0.4375rem;
		border-radius: 1.875rem;
		/* Grows with the text size of the phone, but never past its own part of the bar. */
		font-size: min(0.8125rem, 4.1vw);
		font-weight: 600;
		line-height: 1.2;
	}
	.bottom :global(svg) {
		width: min(1.5rem, 7vw);
		height: min(1.5rem, 7vw);
	}
	.bottom [aria-current] {
		background: color-mix(in srgb, var(--color-chosen) 94%, transparent);
		box-shadow: 0 5px 12px -7px #00000055;
	}
	.bottom :is(a, button:not(.plus)):active {
		background: color-mix(in srgb, var(--color-raise) 60%, transparent);
	}
	.bottom .count {
		position: absolute;
		top: 1px;
		left: calc(50% + 5px);
		min-width: min(1.25rem, 6.3vw);
		height: min(1.25rem, 6.3vw);
		font-size: inherit;
	}
	.plus {
		display: grid;
		justify-self: center;
		place-items: center;
		width: min(3.125rem, 14vw);
		height: min(3.125rem, 14vw);
		border-radius: 50%;
		background: var(--color-ink);
		color: var(--color-on-ink);
		transition: transform 120ms var(--ease-enter);
	}
	.plus:active {
		transform: scale(0.97);
	}

	/* Laptop */
	.brand {
		display: none;
		position: absolute;
		top: 1.8125rem;
		left: 7rem;
		font-size: 1.4375rem;
		font-weight: 780;
		letter-spacing: -0.035em;
	}
	.bar {
		position: sticky;
		z-index: 20;
		top: 0;
		display: grid;
		grid-template-columns: 1fr auto 1fr;
		column-gap: 0.75rem;
		align-items: center;
		padding: calc(1.125rem + env(safe-area-inset-top)) 2rem 1rem 7rem;
		pointer-events: none;
	}
	.bar > * {
		pointer-events: auto;
	}
	.bar .corner {
		grid-column: 3;
		justify-self: end;
	}
	.pill {
		grid-column: 2;
		padding: 0.3125rem;
		border-radius: 2rem;
		box-shadow:
			inset 0 0 0 1px var(--color-edge),
			0 14px 30px -18px #00000050;
	}
	.pill a {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		min-height: 2.875rem;
		padding-inline: 0.6875rem;
		border-radius: 1.4375rem;
		font-weight: 600;
		white-space: nowrap;
	}
	.pill [aria-current] {
		background: var(--color-ink);
		color: var(--color-on-ink);
	}
	.pill a:not([aria-current]):active {
		background: var(--color-raise);
	}
	.dock {
		--color-focus-ring: #4a6b90;
		position: fixed;
		z-index: 20;
		top: 50%;
		left: calc(1.5rem + env(safe-area-inset-left));
		display: grid;
		justify-items: center;
		gap: 0.375rem;
		width: 4rem;
		padding: 0.5rem;
		border-radius: 2rem;
		background: var(--color-panel);
		box-shadow:
			var(--shadow-float),
			inset 0 0 0 1px #ffffff1f;
		transform: translateY(-50%);
	}
	.dock :is(a, button) {
		position: relative;
		display: grid;
		place-items: center;
		width: 3rem;
		height: 3rem;
		border-radius: 50%;
		color: var(--color-on-ink);
	}
	.dock :is(a, button):focus-visible {
		outline-color: #e0e7ee;
		outline-offset: -4px;
	}
	.dock :global(svg) {
		width: 1.4375rem;
		height: 1.4375rem;
	}
	.dock .main {
		background: #fcfcfb;
		color: var(--color-ink);
	}
	.dock .main:focus-visible {
		outline-color: var(--color-focus-ring);
	}
	.dock [aria-current],
	.dock :is(a, button:not(.main)):active {
		background: #ffffff38;
	}
	.dock hr {
		width: 1.75rem;
		height: 1px;
		margin-block: 0.1875rem;
		border: 0;
		background: #ffffff40;
	}
	/* The name of the button, for everyone who does not know the icon yet. */
	.tip {
		position: absolute;
		left: calc(100% + 1rem);
		padding: 0.4375rem 0.75rem;
		border-radius: var(--radius-chip);
		background: var(--color-ink);
		color: var(--color-on-ink);
		font-size: 0.875rem;
		font-weight: 600;
		white-space: nowrap;
		opacity: 0;
		pointer-events: none;
	}
	.tip kbd {
		margin-left: 0.375rem;
		font-family: inherit;
		color: var(--color-on-ink-soft);
	}
	.dock :focus-visible > .tip {
		opacity: 1;
	}
	@media (hover: hover) and (pointer: fine) {
		.dock :hover > .tip {
			opacity: 1;
		}
		.dock :is(a, button:not(.main)):hover {
			background: #ffffff24;
		}
		.dock .main:hover {
			background: #e4e4e0;
		}
		.pill a:not([aria-current]):hover {
			background: color-mix(in srgb, var(--color-raise) 75%, transparent);
		}
		.plus:hover {
			background: var(--color-ink-hover);
		}
	}
	@media (width >= 48rem) {
		main {
			padding: 0.5rem 2rem 2rem 7rem;
		}
	}
	@media (width >= 64rem) {
		.brand {
			display: block;
		}
		.pill a {
			padding-inline: 1.1875rem;
		}
	}
</style>
