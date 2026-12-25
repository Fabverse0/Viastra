import type { Component } from 'svelte';
import BriefcaseIcon from 'phosphor-svelte/lib/BriefcaseIcon';
import CircleIcon from 'phosphor-svelte/lib/CircleIcon';
import GraduationCapIcon from 'phosphor-svelte/lib/GraduationCapIcon';
import HandshakeIcon from 'phosphor-svelte/lib/HandshakeIcon';
import HeartbeatIcon from 'phosphor-svelte/lib/HeartbeatIcon';
import PaletteIcon from 'phosphor-svelte/lib/PaletteIcon';
import UsersThreeIcon from 'phosphor-svelte/lib/UsersThreeIcon';
import WalletIcon from 'phosphor-svelte/lib/WalletIcon';
import type { IconComponentProps } from 'phosphor-svelte';
import type { AreaColor, AreaIcon } from '#lib/api/areas.js';

/** Strong is for icons, ticks and small marks. Soft is for time blocks and calendar chips. */
export type AreaTone = { strong: string; soft: string };

const tone = (color: AreaColor): AreaTone => ({
	strong: `var(--color-area-${color})`,
	soft: `var(--color-area-${color}-soft)`
});

export const areaTones: Record<AreaColor, AreaTone> = {
	gray: tone('gray'),
	red: tone('red'),
	orange: tone('orange'),
	yellow: tone('yellow'),
	green: tone('green'),
	teal: tone('teal'),
	blue: tone('blue'),
	purple: tone('purple'),
	pink: tone('pink')
};

export const areaIcons: Record<AreaIcon, Component<IconComponentProps>> = {
	'graduation-cap': GraduationCapIcon,
	briefcase: BriefcaseIcon,
	'heart-pulse': HeartbeatIcon,
	wallet: WalletIcon,
	users: UsersThreeIcon,
	palette: PaletteIcon,
	handshake: HandshakeIcon,
	circle: CircleIcon
};
