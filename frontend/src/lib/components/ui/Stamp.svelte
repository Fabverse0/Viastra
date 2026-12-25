<script lang="ts">
	import { formatDay } from '#lib/dates.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';

	let {
		date,
		small = false,
		landing = false
	}: {
		/** The day as YYYY-MM-DD. */
		date: string;
		/** Only the number, for a calendar or a collection. */
		small?: boolean;
		/** Plays the landing, at most once a day. Set it when the last focus was just completed. */
		landing?: boolean;
	} = $props();

	const id = $props.id();
	const day = $derived(new Date(`${date}T00:00:00Z`));
	const number = $derived(day.getUTCDate());
	const month = $derived(
		new Intl.DateTimeFormat(getLocale() === 'en' ? 'en-GB' : 'id-ID', {
			month: 'short',
			timeZone: 'UTC'
		})
			.format(day)
			.toUpperCase()
	);
	/** A fixed tilt for each day, so that a row of stamps looks stamped by hand. */
	const tilt = $derived(((number * 37) % 15) - 9);

	/** Small gaps in the ink, always in the same places. */
	const specks = Array.from({ length: 46 }, (_, index) => {
		const angle = index * 2.399;
		const distance = 12 + ((index * 37) % 28);
		return {
			x: 60 + Math.cos(angle) * distance,
			y: 60 + Math.sin(angle) * distance,
			r: 0.4 + ((index * 7) % 5) * 0.17
		};
	});

	const LANDED = 'stamp-landed';

	function land(svg: SVGSVGElement) {
		if (!landing) return;
		try {
			if (localStorage.getItem(LANDED) === date) return;
			localStorage.setItem(LANDED, date);
		} catch {
			// Without storage it may land more than once a day, which does no harm.
		}
		// Browsers refuse, with an error in the console, until someone has touched the page.
		if (navigator.userActivation?.hasBeenActive) navigator.vibrate?.(14);
		if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
		svg.animate(
			[
				{ transform: `scale(1.45) rotate(${tilt - 7}deg)`, opacity: 0 },
				{ transform: `rotate(${tilt}deg)`, opacity: 1 }
			],
			{ duration: 340, easing: 'cubic-bezier(.23,1,.32,1)' }
		);
	}
</script>

<svg
	viewBox="0 0 120 120"
	role="img"
	aria-label={m.ui_stamp_label({ date: formatDay(date) })}
	style:transform="rotate({tilt}deg)"
	{@attach land}
>
	<defs>
		<path id="{id}-top" d="M60 60m-44.5 0a44.5 44.5 0 0 1 89 0" />
		<path id="{id}-bottom" d="M60 60m-51.5 0a51.5 51.5 0 0 0 103 0" />
		<mask id="{id}-ink">
			<rect width="120" height="120" fill="#fff" />
			{#each specks as { x, y, r }, index (index)}
				<circle cx={x} cy={y} {r} fill="#000" />
			{/each}
		</mask>
	</defs>
	<g mask="url(#{id}-ink)" fill="currentColor" text-anchor="middle" aria-hidden="true">
		<g fill="none" stroke="currentColor">
			<circle cx="60" cy="60" r="57" stroke-width={small ? 6 : 3.4} />
			<circle cx="60" cy="60" r={small ? 46 : 38.5} stroke-width={small ? 2.5 : 1.7} />
		</g>
		{#if small}
			<text x="60" y="78" font-size="51" font-weight="750" letter-spacing="-2">{number}</text>
		{:else}
			<text font-size="11.5" font-weight="750" letter-spacing="2.6">
				<textPath href="#{id}-top" startOffset="50%">VIASTRA</textPath>
			</text>
			<text font-size="11" font-weight="700" letter-spacing="2.4">
				<textPath href="#{id}-bottom" startOffset="50%">{day.getUTCFullYear()}</textPath>
			</text>
			<circle cx="12.5" cy="65" r="2" />
			<circle cx="107.5" cy="65" r="2" />
			<text x="59" y="67" font-size="37" font-weight="780" letter-spacing="-1.5">{number}</text>
			<text x="61" y="83" font-size="13.5" font-weight="750" letter-spacing="1.5">{month}</text>
		{/if}
	</g>
</svg>

<style>
	svg {
		display: block;
		width: 100%;
		height: auto;
		overflow: visible;
		font-variant-numeric: tabular-nums;
	}
</style>
