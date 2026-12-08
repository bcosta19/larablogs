import { router } from '@inertiajs/vue3';
import { reactive } from 'vue';
import type { BlogActionState, BlogItem } from '@/types';

/**
 * Blog actions shared by every dashboard theme, with the blog each one is waiting on.
 */
export function useBlogActions(confirmRemoval: (blog: BlogItem) => boolean) {
    const busy = reactive<BlogActionState>({ checking: null, toggling: null, deleting: null });

    const track = (action: keyof BlogActionState, id: number) => {
        busy[action] = id;
        return {
            preserveScroll: true,
            onFinish: () => {
                busy[action] = null;
            },
        };
    };

    return {
        busy,
        checkNow: (id: number) => router.post(`/blogs/${id}/check`, {}, track('checking', id)),
        toggle: (id: number) => router.patch(`/blogs/${id}/toggle`, {}, track('toggling', id)),
        remove: (blog: BlogItem) => {
            if (confirmRemoval(blog))
                router.delete(`/blogs/${blog.id}`, track('deleting', blog.id));
        },
    };
}
