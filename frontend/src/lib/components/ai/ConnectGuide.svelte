<script lang="ts">
	import Tabs from '#lib/components/ui/Tabs.svelte';
	import { connectSteps, isSafeOrigin, programs, type AiProgram } from '#lib/ai/connect.js';
	import { m } from '#lib/paraglide/messages.js';
	import CopyText from './CopyText.svelte';

	let program = $state<AiProgram>('claude');
	const { origin } = location;
	const steps = $derived(connectSteps(program, origin, m.ai_connect_prompt()));
</script>

{#if isSafeOrigin(origin)}
	<Tabs
		items={programs}
		value={program}
		label={m.ai_connect_program()}
		size="small"
		onchange={(next: AiProgram) => (program = next)}
	/>
	{#key program}
		<ol class="mt-4 grid gap-5">
			<li class="min-w-0">
				<h3 class="font-semibold">{m.ai_connect_store()}</h3>
				<p class="mt-0.5 mb-2 text-caption text-ink-soft">{m.ai_connect_store_text()}</p>
				<CopyText text={steps.store} copyLabel={m.ai_copy_command()} />
			</li>
			<li class="min-w-0">
				<h3 class="font-semibold">{m.ai_connect_add()}</h3>
				<p class="mt-0.5 mb-2 text-caption text-ink-soft">{m.ai_connect_add_text()}</p>
				<CopyText text={steps.add} copyLabel={m.ai_copy_command()} />
			</li>
			<li class="min-w-0">
				<h3 class="font-semibold">{m.ai_connect_check()}</h3>
				<p class="mt-0.5 mb-2 text-caption text-ink-soft">{m.ai_connect_check_text()}</p>
				<CopyText text={steps.check} copyLabel={m.ai_copy_command()} />
			</li>
		</ol>
	{/key}
{:else}
	<p class="rounded-block bg-wash p-4">{m.ai_connect_unsafe()}</p>
{/if}
