import type { Component } from 'vue';
import BentoTheme from './BentoTheme.vue';
import EditorialTheme from './EditorialTheme.vue';
import LinearTheme from './LinearTheme.vue';
import NeoBrutalismTheme from './NeoBrutalismTheme.vue';
import TerminalTheme from './TerminalTheme.vue';

export interface DashboardTheme {
    label: string;
    component: Component;
}

export const dashboardThemes = {
    editorial: { label: 'Editorial', component: EditorialTheme },
    linear: { label: 'Linear / Raycast', component: LinearTheme },
    terminal: { label: 'Hacker TUI', component: TerminalTheme },
    neobrutalism: { label: 'Neo-Brutalism', component: NeoBrutalismTheme },
    bento: { label: 'Apple Bento', component: BentoTheme },
} satisfies Record<string, DashboardTheme>;

export type ThemeKey = keyof typeof dashboardThemes;

export const isThemeKey = (value: string | null): value is ThemeKey =>
    value !== null && Object.hasOwn(dashboardThemes, value);
