import { ref } from 'vue';

const STORAGE_KEY = 'larablogs_remote_icons';
// Shared by the menu that changes it and the theme that shows the icons.
const enabled = ref(false);

/**
 * Remote favicons reveal the subscribed domains to Google, so they stay off until the owner opts in.
 */
export function useRemoteIcons() {
    return {
        enabled,
        load: () => {
            enabled.value = localStorage.getItem(STORAGE_KEY) === '1';
        },
        set: (value: boolean) => {
            enabled.value = value;
            if (value) localStorage.setItem(STORAGE_KEY, '1');
            else localStorage.removeItem(STORAGE_KEY);
        },
    };
}
