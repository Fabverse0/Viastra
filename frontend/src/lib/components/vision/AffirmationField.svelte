<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import type { AffirmationForm } from '#lib/vision/form.js';
	import { validity } from '#lib/vision/validity.js';

	let { form = $bindable() }: { form: AffirmationForm } = $props();

	const id = $props.id();
</script>

<label for={id} class="mb-1.5 block text-sm font-semibold">{m.affirmation_content()}</label>
<textarea
	{id}
	class="field"
	rows="3"
	required
	maxlength="500"
	aria-describedby="{id}-hint"
	bind:value={form.content}
	{@attach validity(form.content && !form.content.trim() ? m.affirmation_error_content() : '')}
></textarea>
<p id="{id}-hint" class="mt-1 text-caption text-ink-soft">{m.affirmation_content_hint()}</p>
