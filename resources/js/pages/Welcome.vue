<script setup lang="ts">
import { Head, Link, useForm, router, usePage } from '@inertiajs/vue3';
import { ref, computed, onMounted, watch } from 'vue';
import MailSettingsMenu from '@/components/MailSettingsMenu.vue';
import { dashboardThemes, isThemeKey, type ThemeKey } from '@/components/themes';
import { useBlogActions } from '@/composables/useBlogActions';
import { useRemoteIcons } from '@/composables/useRemoteIcons';
import { provideI18n, type LocaleCode } from '@/i18n';
import type {
    BlogFormData,
    BlogFormField,
    BlogItem,
    BlogPostItem,
    BlogStats,
    FlashMessages,
} from '@/types';

const props = defineProps<{
    locale: LocaleCode;
    blogs: BlogItem[];
    recentPosts: BlogPostItem[];
    stats: BlogStats;
    mailSettingsAvailable: boolean;
    mailSettings: { provider: string; from_address: string } | null;
}>();

const { currentLocale, availableLocales, initLocale, setLocale, t } = provideI18n(props.locale);
if (typeof window !== 'undefined') initLocale();

const page = usePage();
const flash = computed<FlashMessages>(() => {
    const messages = (page.props.flash ?? {}) as FlashMessages;
    return {
        ...messages,
        success: messages.success === 'mail.saved' ? t('mail.saved') : messages.success,
    };
});

const selectedTheme = ref<ThemeKey>('editorial');
const selectTheme = (event: Event) => {
    const theme = (event.target as HTMLSelectElement).value;
    if (isThemeKey(theme)) {
        selectedTheme.value = theme;
        localStorage.setItem('larablogs_theme', theme);
    }
};

const remoteIcons = useRemoteIcons();

// Dark mode is the default for themes that follow the owner's choice; the others keep their palette.
const isDark = ref(true);
const fixedMode = computed(() => dashboardThemes[selectedTheme.value].mode);
const showsDark = computed(() => (fixedMode.value ? fixedMode.value === 'dark' : isDark.value));
const applyTheme = () => document.documentElement.classList.toggle('dark', showsDark.value);
watch(showsDark, applyTheme);
const toggleTheme = () => {
    isDark.value = !isDark.value;
    localStorage.setItem('larablogs_theme_mode', isDark.value ? 'dark' : 'light');
};

onMounted(() => {
    remoteIcons.load();
    const saved = localStorage.getItem('larablogs_theme');
    if (isThemeKey(saved)) selectedTheme.value = saved;
    isDark.value = localStorage.getItem('larablogs_theme_mode') !== 'light';
    applyTheme();
});

const handleLocaleChange = (event: Event) => {
    setLocale((event.target as HTMLSelectElement).value as LocaleCode);
};

const form = useForm<BlogFormData>({
    url: '',
    // Alerts go to the owner by default; the field stays editable for another inbox.
    notify_email: page.props.auth.user.email,
    title: '',
});
const updateForm = (field: BlogFormField, value: string) => {
    form[field] = value;
};
const submitBlog = () => {
    form.post('/blogs', {
        preserveScroll: true,
        onSuccess: () => form.reset(),
    });
};
const prefill = (title: string, url: string) => {
    form.title = title;
    form.url = url;
};

const { busy, checkNow, toggle, remove } = useBlogActions((blog) =>
    confirm(t('blogs.confirm_delete', { title: blog.title })),
);
</script>

<template>
    <Head :title="t('header.title') + ' - ' + t('header.badge')" />

    <nav :class="{ 'is-dark': showsDark }" class="theme-nav" :aria-label="t('theme.choose')">
        <div class="max-w-4xl mx-auto">
            <!-- Barra de Ferramentas Superior: Idioma e Tema -->
            <div class="flex flex-wrap items-center justify-between gap-3 font-sans text-xs">
                <!-- Seletor de Idioma -->
                <div class="flex items-center gap-1.5">
                    <span class="text-slate-400 dark:text-slate-500">🌐</span>
                    <div class="relative inline-block">
                        <select
                            v-model="currentLocale"
                            dusk="locale-select"
                            class="appearance-none bg-white dark:bg-[#1C1A18] border border-[#D5CEC2] dark:border-[#38342E] text-[#544E46] dark:text-[#B5ADA3] pl-2.5 pr-7 py-1.5 rounded-full font-medium focus:outline-none focus:border-[#2C2825] dark:focus:border-[#F5F2EB] shadow-2xs transition cursor-pointer"
                            @change="handleLocaleChange"
                        >
                            <option
                                v-for="loc in availableLocales"
                                :key="loc.code"
                                :value="loc.code"
                            >
                                {{ loc.flag }} {{ loc.name }}
                            </option>
                        </select>
                        <span
                            class="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-2 text-[#756D63] dark:text-[#9C9488]"
                        >
                            <svg
                                class="w-3 h-3"
                                fill="none"
                                stroke="currentColor"
                                viewBox="0 0 24 24"
                            >
                                <path
                                    stroke-linecap="round"
                                    stroke-linejoin="round"
                                    stroke-width="2"
                                    d="M19 9l-7 7-7-7"
                                />
                            </svg>
                        </span>
                    </div>
                </div>

                <div class="nav-actions">
                    <!-- Botão Alternador de Tema Claro / Escuro -->
                    <button
                        v-if="!fixedMode"
                        dusk="theme-toggle"
                        type="button"
                        class="inline-flex items-center gap-2 px-3 py-1.5 rounded-full border border-[#D5CEC2] dark:border-[#38342E] bg-white dark:bg-[#1C1A18] hover:bg-[#FAF8F5] dark:hover:bg-[#25221E] text-xs text-[#544E46] dark:text-[#B5ADA3] transition shadow-2xs"
                        :title="isDark ? t('theme.light') : t('theme.dark')"
                        @click="toggleTheme"
                    >
                        <svg
                            v-if="isDark"
                            class="w-3.5 h-3.5 text-amber-400"
                            fill="none"
                            stroke="currentColor"
                            viewBox="0 0 24 24"
                        >
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                stroke-width="2"
                                d="M12 3v1m0 16v1m9-9h-1M4 12H3m15.364 6.364l-.707-.707M6.343 6.343l-.707-.707m12.728 0l-.707.707M6.343 17.657l-.707.707M16 12a4 4 0 11-8 0 4 4 0 018 0z"
                            />
                        </svg>
                        <svg
                            v-else
                            class="w-3.5 h-3.5 text-slate-600"
                            fill="none"
                            stroke="currentColor"
                            viewBox="0 0 24 24"
                        >
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                stroke-width="2"
                                d="M20.354 15.354A9 9 0 018.646 3.646 9.003 9.003 0 0012 21a9.003 9.003 0 008.354-5.646z"
                            />
                        </svg>
                        <span class="font-medium">{{
                            isDark ? t('theme.light') : t('theme.dark')
                        }}</span>
                    </button>
                    <details class="theme-menu">
                        <summary
                            dusk="design-menu"
                            :aria-label="t('theme.choose')"
                            :title="t('theme.choose')"
                        >
                            <svg
                                width="18"
                                height="18"
                                viewBox="0 0 24 24"
                                fill="none"
                                stroke="currentColor"
                                stroke-width="2"
                                aria-hidden="true"
                            >
                                <path d="M4 6h16M4 12h16M4 18h16" />
                            </svg>
                        </summary>
                        <div class="theme-panel">
                            <Link href="/account/password" class="block px-1 py-2">{{
                                t('auth.change_password')
                            }}</Link>
                            <button
                                type="button"
                                class="block px-1 py-2 cursor-pointer"
                                @click="router.post('/logout')"
                            >
                                {{ t('auth.logout') }}
                            </button>
                            <details class="theme-submenu">
                                <summary dusk="design-submenu">{{ t('theme.name') }}</summary>
                                <div class="theme-picker">
                                    <label for="design-theme">{{ t('theme.choose') }}</label>
                                    <select
                                        id="design-theme"
                                        dusk="design-select"
                                        :value="selectedTheme"
                                        @change="selectTheme"
                                    >
                                        <option
                                            v-for="(theme, key) in dashboardThemes"
                                            :key="key"
                                            :value="key"
                                        >
                                            {{ theme.label }}
                                        </option>
                                    </select>
                                    <label
                                        v-if="selectedTheme === 'editorial'"
                                        class="theme-option"
                                    >
                                        <input
                                            dusk="remote-icons"
                                            type="checkbox"
                                            :checked="remoteIcons.enabled.value"
                                            @change="
                                                remoteIcons.set(
                                                    ($event.target as HTMLInputElement).checked,
                                                )
                                            "
                                        />
                                        <span>{{ t('theme.remote_icons') }}</span>
                                    </label>
                                    <small v-if="selectedTheme === 'editorial'">{{
                                        t('theme.remote_icons_help')
                                    }}</small>
                                </div>
                            </details>
                            <MailSettingsMenu
                                v-if="mailSettingsAvailable"
                                :from-address="mailSettings?.from_address ?? null"
                            />
                        </div>
                    </details>
                </div>
            </div>
        </div>
    </nav>
    <component
        :is="dashboardThemes[selectedTheme].component"
        :blogs="blogs"
        :recent-posts="recentPosts"
        :stats="stats"
        :flash="flash"
        :form="form"
        :busy="busy"
        @update-form="updateForm"
        @submit="submitBlog"
        @prefill="prefill"
        @check-now="checkNow"
        @toggle="toggle"
        @delete="remove"
    />
</template>

<style scoped>
.theme-nav {
    padding: 1.5rem 1.5rem 0.75rem;
    background: #fbf9f5;
    color: #544e46;
}
.theme-nav.is-dark {
    background: #141210;
    color: #dcd7ce;
}
.nav-actions {
    display: flex;
    align-items: center;
    gap: 0.5rem;
}
.theme-menu {
    position: relative;
}
.theme-menu > summary {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 2rem;
    height: 2rem;
    cursor: pointer;
    border: 1px solid #d5cec2;
    border-radius: 999px;
    background: #fff;
    color: #544e46;
    list-style: none;
}
.theme-menu > summary::-webkit-details-marker {
    display: none;
}
.is-dark .theme-menu > summary {
    border-color: #38342e;
    background: #1c1a18;
    color: #eae6df;
}
.theme-menu :deep(summary:focus-visible) {
    outline: 3px solid #d99c26;
    outline-offset: 2px;
}
.theme-panel {
    position: absolute;
    z-index: 20;
    right: 0;
    top: calc(100% + 0.5rem);
    width: min(18rem, calc(100vw - 3rem));
    padding: 0.75rem;
    border: 1px solid #d5cec2;
    border-radius: 0.6rem;
    background: #fbf9f5;
    box-shadow: 0 8px 24px #0003;
    font:
        500 0.875rem system-ui,
        sans-serif;
}
.is-dark .theme-panel {
    background: #1c1a18;
    border-color: #38342e;
}
/* Submenus may come from child components such as the mail settings. */
.theme-panel :deep(.theme-submenu > summary) {
    cursor: pointer;
    padding: 0.35rem;
}
.theme-panel :deep(.theme-picker) {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 0.5rem;
    padding: 0.6rem 0.35rem 0.35rem;
}
.theme-panel :deep(.theme-picker select),
.theme-panel :deep(.theme-picker input:not([type='checkbox'])),
.theme-panel :deep(.theme-picker button) {
    border: 1px solid #d5cec2;
    border-radius: 999px;
    background: #fff;
    color: #544e46;
    padding: 0.35rem 0.7rem;
}
.is-dark .theme-panel :deep(.theme-picker select),
.is-dark .theme-panel :deep(.theme-picker input:not([type='checkbox'])),
.is-dark .theme-panel :deep(.theme-picker button) {
    border-color: #38342e;
    background: #1c1a18;
    color: #eae6df;
}
.theme-panel :deep(.theme-picker button) {
    cursor: pointer;
}
.theme-picker .theme-option {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    cursor: pointer;
}
.theme-picker small {
    font-size: 0.75rem;
    opacity: 0.75;
}
.theme-panel :deep(.theme-picker :focus-visible) {
    outline: 3px solid #d99c26;
    outline-offset: 2px;
}
</style>
