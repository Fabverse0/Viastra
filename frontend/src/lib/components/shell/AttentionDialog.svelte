<script lang="ts">
	import Loadable from '#lib/components/Loadable.svelte';
	import Dialog from '#lib/components/ui/Dialog.svelte';
	import type { Resource } from '#lib/data/resource.svelte.js';
	import { m } from '#lib/paraglide/messages.js';
	import { attentionEntries } from '#lib/search/entries.js';
	import type { Attention } from './attention.js';

	let { open = $bindable(false), attention }: { open?: boolean; attention: Resource<Attention> } =
		$props();
</script>

<Dialog bind:open title={m.shell_attention()}>
	{#snippet children(close)}
		<Loadable resource={attention}>
			{#snippet children(data: Attention)}
				<ul>
					{#each attentionEntries(data) as { key, icon: Icon, href, title, detail, late } (key)}
						<li>
							<!-- The address was resolved when the entry was made. -->
							<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -->
							<a class="entry" {href} onclick={close}>
								<Icon weight="bold" size="1.375rem" class="shrink-0" aria-hidden="true" />
								<span class="min-w-0">
									<span class="block font-semibold wrap-anywhere">{title}</span>
									<span class={['text-caption', late ? 'text-late' : 'text-ink-soft']}>
										{detail}
									</span>
								</span>
							</a>
						</li>
					{:else}
						<li class="py-2 text-ink-soft">{m.shell_nothing()}</li>
					{/each}
				</ul>
			{/snippet}
		</Loadable>
	{/snippet}
</Dialog>

<style>
	.entry {
		display: flex;
		align-items: center;
		gap: 0.875rem;
		min-height: 3.5rem;
		margin-inline: -0.5rem;
		padding: 0.5rem;
		border-radius: var(--radius-block);
	}
	.entry:active {
		background: var(--color-wash);
	}
	@media (hover: hover) and (pointer: fine) {
		.entry:hover {
			background: var(--color-wash);
		}
	}
</style>
