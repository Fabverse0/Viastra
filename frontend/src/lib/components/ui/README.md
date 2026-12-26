# Shared components

The look is described in [DESIGN.md](../../../../../DESIGN.md). Use these parts and the classes and tokens of `src/routes/layout.css` instead of writing your own. Import with `#lib/components/ui/Name.svelte`.

## Classes

| Class                                    | For                                                                                                                                                                 |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `card`, `card-ink`                       | Paper card and black card. Inside `card-ink`, fields, buttons, chips, focus rings and `text-muted-foreground` turn light by themselves. Never put a card in a card. |
| `button`, `button-solid`, `button-quiet` | Normal, main (one per view) and text only. Each works alone, and as `button button-solid`.                                                                          |
| `icon-button`                            | Round, 48px. Needs an `aria-label`. Give the icon `aria-hidden="true"`.                                                                                             |
| `field`, `choice`                        | An input, select or textarea, and a label around a checkbox or radio.                                                                                               |
| `chip`, `chip-late`, `chip-attention`    | A status in words. Not a button.                                                                                                                                    |
| `count`                                  | The orange number of open tasks. Nothing else is orange, except what marks now.                                                                                     |

## Tokens

- Colours: `text-ink-soft`, `bg-paper-strong`, `bg-sheet`, `bg-late-soft`, `text-late`, `text-signal`, `text-holiday`, `bg-wash` (light grey fill), `border-hairline` (separator). Area colours come from `areaTones` in `#lib/areas/look.js`.
- Sizes from DESIGN.md section 3, with weight, line height and the size for a phone or laptop included: `text-page`, `text-greeting`, `text-focus`, `text-goal`, `text-group`, `text-heading` (card titles), `text-task`, `text-caption`.
- Corners: `rounded-card`, `rounded-dialog`, `rounded-block`, `rounded-field`, `rounded-tick`, `rounded-chip`.
- Motion: `ease-enter`, `ease-move`, `ease-sheet`. Reduced motion is handled for CSS in one place. Check `prefers-reduced-motion` yourself for `element.animate()`.

A laptop layout starts at `md` (768px).

## Icons

Import one by one, never from `phosphor-svelte` itself: `bold` for buttons and menus, `fill` for areas.

```svelte
import PlusIcon from 'phosphor-svelte/lib/PlusIcon';
<button type="button" class="icon-button" aria-label={m.task_add()}>
	<PlusIcon weight="bold" aria-hidden="true" />
</button>
```

## Components

### AreaIcon, AreaLabel

The icon of an area, and the icon with its name. `area` is an `Area` or nothing. `AreaIcon` also takes `size` (default `1.25rem`). The icon is hidden from screen readers, so show the name nearby.

```svelte
<AreaLabel area={areas.find(({ id }) => id === task.areaId)} />
```

### Tick

The check box of a task. Props: `checked`, `label` (name the task, it is read out and not shown), `color` (the colour of the area, default `gray`), `disabled`, `onchange(checked)`. It fills at once, waits for the promise of `onchange`, and then follows `checked` again.

```svelte
<Tick checked={done} label={task.title} color={area?.color} onchange={(next) => save(next)} />
```

### Tabs

Props: `items` (`{ value, label, count? }[]`), `value`, `label` (what is being chosen), `size` (`normal` or `small` for a filter), `fill` (whole width), `onchange(value)`.

```svelte
<Tabs items={views} value={view} label={m.tasks_filter_status()} fill onchange={show} />
```

### NumberField

A field for an amount or a percentage, with its label. `value` (bindable) is the text as it was typed, so keep text in the form and use `readNumber` of `#lib/numbers.js` to get the number. It says how "15000000" was read, and refuses what could mean two things. Never use `type="number"` for an amount: it reads "15.000" as 15. Props: `label`, `limits` (`amount` or `wholePercent`), `wrong` (the message), `required`, `readonly`, `children` (a button beside it).

```svelte
<NumberField bind:value={form.targetValue} label={m.goal_target()} required />
```

### Dialog

A dialog on a laptop and a sheet at the bottom of a phone. Escape, the back gesture, the close button and a click outside close it, and focus goes back to the button that opened it. Props: `open` (bindable), `title`, `onclose`, `kind` (`panel` is for search). The content only exists while it is open, so keep text that must survive closing outside of it. `children` gets a `close` function. Put `data-autofocus` on the field to start in, or around a component that has a `.field`.

```svelte
<Dialog bind:open title={m.task_add()}>
	{#snippet children(close)}
		<form onsubmit={save}><input class="field" data-autofocus /></form>
	{/snippet}
</Dialog>
```

### Messages with undo

The `Toaster` is already on every page. Only show a message, from any file:

```ts
import { toast } from '#lib/ui/toast.svelte.js';
toast.show({
	text: m.task_done({ title }),
	undo: () => action.run(() => patchTask(id, { completed: false }))
});
```

It stays 7 seconds, longer while pointed at or focused. The button and Ctrl+Z call `undo` once. When `undo` rejects, the message says what went wrong. `Action.run` does not reject, so show its `error` yourself. A new message replaces the old one.

### Ring

Progress of a goal. Props: `progress` (0 to 100 or null), `segments` (`{ done, progress? }[]`, one per milestone in order; the first one that is not done is the current one), `label` (the progress in words), `compact` (small, for a list), `children` (replaces the percentage in the middle).

```svelte
<Ring progress={goal.progress} segments={milestones} label={describeProgress(goal)} />
```

### Stamp

The date stamp of a day on which every focus is done. Props: `date` (YYYY-MM-DD), `small` (only the number), `landing` (plays the landing and vibrates, at most once a day). It is as wide as its parent and takes the text colour.

```svelte
<span class="block w-30"><Stamp date={today} landing={justCompleted} /></span>
```

### Sky

The greeting card. The background follows the clock of the device. Pass `period` (`morning`, `day`, `night`) to choose it. It is already a `card`.

```svelte
<Sky><h2 class="text-greeting">{greeting}</h2></Sky>
```

### EmptyState

One sentence (`text`) and one button or link as children.

```svelte
<EmptyState text={m.tasks_empty()}><button class="button">{m.task_add()}</button></EmptyState>
```

### PageHeader

The title row, which also sets the title of the browser tab. Props: `title`, `detail`, and the snippets `tabs` and `actions` (at most two buttons).

```svelte
<PageHeader title={m.nav_tasks()}>
	{#snippet actions()}<button class="button-solid">{m.task_add()}</button>{/snippet}
</PageHeader>
```
