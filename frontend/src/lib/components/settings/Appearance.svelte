<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { chooseTheme, currentTheme, themes } from '#lib/ui/theme.js';

	let theme = $state(currentTheme());
	const labels = {
		system: m.theme_system,
		light: m.theme_light,
		dark: m.theme_dark
	};
</script>

<section class="card min-w-0">
	<fieldset>
		<legend class="text-heading">{m.theme_title()}</legend>
		<p class="mb-1 text-ink-soft">{m.theme_text()}</p>
		<div class="flex flex-wrap gap-x-6">
			{#each themes as value (value)}
				<label class="choice">
					<input
						type="radio"
						name="theme"
						{value}
						bind:group={theme}
						onchange={() => chooseTheme(value)}
					/>
					{labels[value]()}
				</label>
			{/each}
		</div>
	</fieldset>
</section>
