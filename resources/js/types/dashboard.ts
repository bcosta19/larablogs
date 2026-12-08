import type { InertiaForm } from '@inertiajs/vue3';
import type { BlogItem, BlogPostItem, BlogStats, FlashMessages } from './blog';

export interface BlogFormData {
    url: string;
    notify_email: string;
    title: string;
}

export type BlogFormField = keyof BlogFormData;

/** Id of the blog whose action is waiting for the server, per action. */
export interface BlogActionState {
    checking: number | null;
    toggling: number | null;
    deleting: number | null;
}

/** Contract shared by every dashboard theme. */
export interface DashboardThemeProps {
    blogs: BlogItem[];
    recentPosts: BlogPostItem[];
    stats: BlogStats;
    flash: FlashMessages;
    form: InertiaForm<BlogFormData>;
    busy: BlogActionState;
}

export interface DashboardThemeEmits {
    submit: [];
    updateForm: [field: BlogFormField, value: string];
    prefill: [title: string, url: string];
    checkNow: [id: number];
    toggle: [id: number];
    delete: [blog: BlogItem];
}
