import type { Component } from 'vue';
import BentoTheme from './BentoTheme.vue';
import EditorialTheme from './EditorialTheme.vue';
import LinearTheme from './LinearTheme.vue';
import NeoBrutalismTheme from './NeoBrutalismTheme.vue';
import TerminalTheme from './TerminalTheme.vue';

export interface DashboardTheme {
    label: string;
    component: Component;
    /** Palette the theme always uses; null when it follows the owner's light/dark choice. */
    mode: 'light' | 'dark' | null;
}

export const dashboardThemes = {
    editorial: { label: 'Editorial', component: EditorialTheme, mode: null },
    linear: { label: 'Linear / Raycast', component: LinearTheme, mode: 'dark' },
    terminal: { label: 'Hacker TUI', component: TerminalTheme, mode: 'dark' },
    neobrutalism: { label: 'Neo-Brutalism', component: NeoBrutalismTheme, mode: 'light' },
    bento: { label: 'Apple Bento', component: BentoTheme, mode: 'light' },
} satisfies Record<string, DashboardTheme>;

export type ThemeKey = keyof typeof dashboardThemes;

export const isThemeKey = (value: string | null): value is ThemeKey =>
    value !== null && Object.hasOwn(dashboardThemes, value);
