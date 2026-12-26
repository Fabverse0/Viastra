<script lang="ts">
	/**
	 * A name that someone gave. In quotes and with a direction of its own, so that it never reads
	 * as words of the app. Put it beside a label, not inside a sentence.
	 */
	let { text }: { text: string } = $props();
</script>

<bdi class="font-semibold wrap-anywhere">“{text}”</bdi>
