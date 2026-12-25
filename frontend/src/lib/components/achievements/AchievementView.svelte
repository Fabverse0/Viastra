<script lang="ts">
	import { untrack } from 'svelte';
	import {
		getAchievement,
		patchAchievement,
		type Achievement,
		type PatchAchievementInput
	} from '#lib/api/achievements.js';
	import type { User } from '#lib/api/auth.js';
	import { getLinks } from '#lib/api/links.js';
	import { sourceLabel } from '#lib/achievements/labels.js';
	import { useToday } from '#lib/achievements/today.svelte.js';
	import ErrorNote from '#lib/components/ErrorNote.svelte';
	import Loadable from '#lib/components/Loadable.svelte';
	import NoteLinks from '#lib/components/notes/NoteLinks.svelte';
	import AreaLabel from '#lib/components/ui/AreaLabel.svelte';
	import PageHeader from '#lib/components/ui/PageHeader.svelte';
	import { Action, refreshAll, useResource, type Loaded } from '#lib/data/resource.svelte.js';
	import { formatDate } from '#lib/dates.js';
	import { listAllAreas } from '#lib/goals/areas.js';
	import { areaLabel } from '#lib/goals/describe.js';
	import Markdown from '#lib/markdown/Markdown.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { toast } from '#lib/ui/toast.svelte.js';
	import AchievementEditor from './AchievementEditor.svelte';
	import EvidenceCard from './EvidenceCard.svelte';
	import OriginCard from './OriginCard.svelte';
	import PostDialog from './PostDialog.svelte';
	import UsedCard from './UsedCard.svelte';

	let { id: shown, user }: { id: string; user: User } = $props();
	// Undo still works after leaving, when the address already names another achievement.
	const id = untrack(() => shown);

	const today = useToday(() => user.timeZone);
	const detail = useResource(async (signal) => {
		const [achievement, areas] = await Promise.all([
			getAchievement(id, { signal }),
			listAllAreas({ signal })
		]);
		return { achievement, areas };
	});
	const links = useResource((signal) => getLinks('achievement', id, { signal }));
	const restoring = new Action();
	const posting = new Action();

	/** Shows an answer right away, because loading the achievement again may fail. */
	function accept(achievement: Achievement) {
		if (detail.data) detail.data = { ...detail.data, achievement };
	}

	async function send(changes: PatchAchievementInput): Promise<Achievement> {
		const answer = await patchAchievement(id, changes);
		accept(answer);
		return answer;
	}

	function mark(postedOn: string | null): Promise<boolean> {
		const before = detail.data?.achievement.linkedinPostedOn ?? null;
		return posting.run(
			() => send({ linkedinPostedOn: postedOn }),
			() =>
				toast.show({
					text: postedOn
						? m.achievement_post_marked({ date: formatDate(postedOn) })
						: m.achievement_post_cleared(),
					undo: async () => {
						await send({ linkedinPostedOn: before });
						await refreshAll();
					}
				})
		);
	}
</script>

<PageHeader title={detail.data?.achievement.title ?? m.nav_achievements()}>
	{#snippet actions()}
		{#if detail.data}
			{const { achievement, areas } = $derived(detail.data)}
			<PostDialog {achievement} today={today.date} action={posting} {mark} />
			<AchievementEditor {achievement} {areas} today={today.date} userId={user.id} {send} />
		{/if}
	{/snippet}
</PageHeader>
<Loadable resource={detail}>
	{#snippet children({ achievement, areas }: Loaded<typeof detail>)}
		{const area = $derived(areas.find((one) => one.id === achievement.areaId))}
		<div class="grid grid-cols-[minmax(0,1fr)] items-start gap-3.5 lg:grid-cols-12">
			<div class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-3.5 lg:col-span-7">
				<section class="card">
					<h2 class="sr-only">{m.achievement_about()}</h2>
					<p class="flex flex-wrap items-center gap-x-4 gap-y-1 text-ink-soft">
						<time class="font-semibold text-ink tabular-nums" datetime={achievement.date}>
							{formatDate(achievement.date)}
						</time>
						<span class="min-w-0 text-ink">
							<AreaLabel area={area && { ...area, name: areaLabel(area) }} />
						</span>
						<span>{sourceLabel(achievement)}</span>
					</p>
					{#if achievement.archivedAt !== null}
						<div class="mt-4 flex flex-wrap items-center gap-3">
							<p role="status">{m.achievement_archived()}</p>
							<button
								type="button"
								class="button"
								aria-disabled={restoring.pending}
								onclick={() => void restoring.run(() => send({ archived: false }))}
							>
								{m.restore()}
							</button>
						</div>
					{/if}
					<ErrorNote error={restoring.error} />
					<div class="mt-4">
						{#if achievement.description.trim()}
							<Markdown source={achievement.description} />
						{:else}
							<p class="text-ink-soft">{m.achievement_no_description()}</p>
						{/if}
					</div>
				</section>
				<EvidenceCard {achievement} {send} />
			</div>
			<div class="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-3.5 lg:col-span-5">
				<UsedCard {achievement} today={today.date} {accept} action={posting} {mark} />
				{#if achievement.goalId}
					<OriginCard goalId={achievement.goalId} milestoneId={achievement.milestoneId} />
				{/if}
				<div>
					<Loadable resource={links}>
						{#snippet children(data: Loaded<typeof links>)}
							<NoteLinks {data} outgoing={false} />
						{/snippet}
					</Loadable>
				</div>
			</div>
		</div>
	{/snippet}
</Loadable>
