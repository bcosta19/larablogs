<script setup lang="ts">
import { ref } from 'vue';
import { useRemoteIcons } from '@/composables/useRemoteIcons';
import { injectI18n } from '@/i18n';
import type { BlogFormField, DashboardThemeEmits, DashboardThemeProps } from '@/types';

defineProps<DashboardThemeProps>();
const emit = defineEmits<DashboardThemeEmits>();

const { t, formatDate, formatRelative } = injectI18n();
const { enabled: remoteIcons } = useRemoteIcons();
const activeTab = ref<'blogs' | 'posts'>('blogs');

const update = (field: BlogFormField, event: Event) =>
    emit('updateForm', field, (event.target as HTMLInputElement).value);

const getFaviconUrl = (url: string): string => {
    let domain = url;
    try {
        domain = new URL(url.startsWith('http') ? url : `https://${url}`).hostname;
    } catch {
        // Keep the stored value when it is not a valid URL.
    }
    return `https://www.google.com/s2/favicons?domain=${encodeURIComponent(domain)}&sz=64`;
};

const hideImage = (event: Event) => {
    (event.target as HTMLElement).style.display = 'none';
};
</script>

<template>
    <div
        class="min-h-screen bg-[#FBF9F5] dark:bg-[#141210] text-[#2C2825] dark:text-[#DCD7CE] font-serif transition-colors duration-200 selection:bg-[#EAE5DC] dark:selection:bg-[#38332B] selection:text-[#1A1816] dark:selection:text-[#F5F2EB]"
    >
        <!-- Cabeçalho Editorial com Borda Dupla Clássica -->
        <header
            class="border-b border-[#E6E1D8] dark:border-[#2D2A26] bg-[#FBF9F5] dark:bg-[#141210] transition-colors duration-200"
        >
            <div class="max-w-4xl mx-auto px-6 pt-6 pb-8 relative">
                <div class="text-center">
                    <div
                        class="inline-block border-b-2 border-t-2 border-[#2C2825] dark:border-[#DCD7CE] py-1 px-4 mb-3"
                    >
                        <span
                            class="font-sans text-[11px] tracking-[0.25em] uppercase font-bold text-[#6B635B] dark:text-[#A8A096]"
                        >
                            {{ t('header.badge') }}
                        </span>
                    </div>
                    <h1
                        class="text-4xl md:text-5xl font-normal tracking-tight text-[#1C1A18] dark:text-[#F5F2EB]"
                    >
                        {{ t('header.title') }}
                    </h1>
                    <p
                        class="mt-2 text-base text-[#756D63] dark:text-[#9C9488] font-sans italic max-w-lg mx-auto"
                    >
                        {{ t('header.subtitle') }}
                    </p>

                    <!-- Estatísticas Estilo Folhetim -->
                    <div
                        class="mt-6 flex items-center justify-center gap-6 text-xs font-sans text-[#756D63] dark:text-[#9C9488] border-t border-[#EAE5DC] dark:border-[#2A2723] pt-4"
                    >
                        <span
                            ><strong>{{
                                t('header.stats_registered', { count: stats.total_blogs })
                            }}</strong></span
                        >
                        <span>&bull;</span>
                        <span
                            ><strong>{{
                                t('header.stats_active', { count: stats.active_blogs })
                            }}</strong></span
                        >
                        <span>&bull;</span>
                        <span
                            ><strong>{{
                                t('header.stats_archived', { count: stats.total_posts })
                            }}</strong></span
                        >
                    </div>
                </div>
            </div>
        </header>

        <!-- Mensagens de Alerta Flash -->
        <div class="max-w-4xl mx-auto px-6 pt-6 font-sans">
            <div
                v-if="flash.success"
                class="p-4 bg-[#F2F7F2] dark:bg-[#122E1B]/80 border-l-4 border-[#2E6F40] dark:border-[#3B8A52] text-[#1E4A2B] dark:text-[#A7F3D0] text-sm mb-4 shadow-xs"
            >
                {{ flash.success }}
            </div>
            <div
                v-if="flash.error"
                class="p-4 bg-[#FDF2F2] dark:bg-[#3D1414]/80 border-l-4 border-[#A32D2D] dark:border-[#EF4444] text-[#6E1C1C] dark:text-[#FECDD3] text-sm mb-4 shadow-xs"
            >
                {{ flash.error }}
            </div>
            <div
                v-if="flash.info"
                class="p-4 bg-[#F3F6FA] dark:bg-[#142338]/80 border-l-4 border-[#2D5A8A] dark:border-[#38BDF8] text-[#1C3A5A] dark:text-[#BAE6FD] text-sm mb-4 shadow-xs"
            >
                {{ flash.info }}
            </div>
        </div>

        <main class="max-w-4xl mx-auto px-6 py-6 space-y-10">
            <!-- Formulário no Estilo Ficha Catalográfica -->
            <section
                class="bg-white dark:bg-[#1C1A18] border border-[#E4DFD5] dark:border-[#2D2A26] p-8 shadow-xs transition-colors duration-200"
            >
                <h2 class="text-xl font-normal text-[#1A1816] dark:text-[#F5F2EB] mb-1">
                    {{ t('form.title') }}
                </h2>
                <p class="text-xs font-sans text-[#756D63] dark:text-[#9C9488] mb-6">
                    {{ t('form.subtitle') }}
                </p>

                <form class="space-y-5 font-sans" @submit.prevent="emit('submit')">
                    <div class="grid grid-cols-1 md:grid-cols-12 gap-4">
                        <div class="md:col-span-5">
                            <label
                                class="block text-xs font-bold uppercase tracking-wider text-[#544E46] dark:text-[#B5ADA3] mb-1"
                            >
                                {{ t('form.url_label') }}
                            </label>
                            <input
                                :value="form.url"
                                dusk="input-url"
                                type="text"
                                :placeholder="t('form.url_placeholder')"
                                class="w-full bg-[#FAF8F5] dark:bg-[#141210] border border-[#D5CEC2] dark:border-[#38342E] px-3.5 py-2.5 text-sm text-[#2C2825] dark:text-[#F5F2EB] placeholder-[#9E978E] dark:placeholder-[#6B655D] focus:outline-none focus:border-[#2C2825] dark:focus:border-[#F5F2EB] focus:bg-white dark:focus:bg-[#181614] transition"
                                @input="update('url', $event)"
                            />
                            <p
                                v-if="form.errors.url"
                                class="text-xs text-[#A32D2D] dark:text-[#F87171] mt-1"
                            >
                                {{ form.errors.url }}
                            </p>
                        </div>

                        <div class="md:col-span-4">
                            <label
                                class="block text-xs font-bold uppercase tracking-wider text-[#544E46] dark:text-[#B5ADA3] mb-1"
                            >
                                {{ t('form.email_label') }}
                            </label>
                            <input
                                :value="form.notify_email"
                                dusk="input-email"
                                type="email"
                                :placeholder="t('form.email_placeholder')"
                                class="w-full bg-[#FAF8F5] dark:bg-[#141210] border border-[#D5CEC2] dark:border-[#38342E] px-3.5 py-2.5 text-sm text-[#2C2825] dark:text-[#F5F2EB] placeholder-[#9E978E] dark:placeholder-[#6B655D] focus:outline-none focus:border-[#2C2825] dark:focus:border-[#F5F2EB] focus:bg-white dark:focus:bg-[#181614] transition"
                                @input="update('notify_email', $event)"
                            />
                            <p
                                v-if="form.errors.notify_email"
                                class="text-xs text-[#A32D2D] dark:text-[#F87171] mt-1"
                            >
                                {{ form.errors.notify_email }}
                            </p>
                        </div>

                        <div class="md:col-span-3">
                            <label
                                class="block text-xs font-bold uppercase tracking-wider text-[#756D63] dark:text-[#9C9488] mb-1"
                            >
                                {{ t('form.title_label') }}
                            </label>
                            <input
                                :value="form.title"
                                dusk="input-title"
                                type="text"
                                :placeholder="t('form.title_placeholder')"
                                class="w-full bg-[#FAF8F5] dark:bg-[#141210] border border-[#D5CEC2] dark:border-[#38342E] px-3.5 py-2.5 text-sm text-[#2C2825] dark:text-[#F5F2EB] placeholder-[#9E978E] dark:placeholder-[#6B655D] focus:outline-none focus:border-[#2C2825] dark:focus:border-[#F5F2EB] focus:bg-white dark:focus:bg-[#181614] transition"
                                @input="update('title', $event)"
                            />
                        </div>
                    </div>

                    <div
                        class="flex flex-col sm:flex-row items-center justify-between gap-4 pt-2 border-t border-[#EFEBE4] dark:border-[#2A2723]"
                    >
                        <div
                            class="flex items-center gap-2 text-xs text-[#756D63] dark:text-[#9C9488]"
                        >
                            <span>{{ t('form.suggestions') }}</span>
                            <button
                                dusk="suggest-laravel-news"
                                type="button"
                                class="underline hover:text-[#1A1816] dark:hover:text-[#F5F2EB]"
                                @click="emit('prefill', 'Laravel News', 'https://laravel-news.com')"
                            >
                                Laravel News
                            </button>
                            <span>&bull;</span>
                            <button
                                type="button"
                                class="underline hover:text-[#1A1816] dark:hover:text-[#F5F2EB]"
                                @click="emit('prefill', 'Overreacted', 'https://overreacted.io')"
                            >
                                Overreacted
                            </button>
                            <span>&bull;</span>
                            <button
                                type="button"
                                class="underline hover:text-[#1A1816] dark:hover:text-[#F5F2EB]"
                                @click="emit('prefill', 'GitHub Blog', 'https://github.blog')"
                            >
                                GitHub Blog
                            </button>
                        </div>

                        <button
                            dusk="submit-blog"
                            type="submit"
                            :disabled="form.processing"
                            class="px-6 py-2.5 bg-[#2C2825] dark:bg-[#F5F2EB] hover:bg-[#1A1816] dark:hover:bg-white text-[#FBF9F5] dark:text-[#141210] text-xs font-bold uppercase tracking-widest transition disabled:opacity-50"
                        >
                            {{ form.processing ? t('form.submitting') : t('form.submit') }}
                        </button>
                    </div>
                </form>
            </section>

            <!-- Abas com Estilo Editorial -->
            <div
                class="flex items-center gap-6 border-b border-[#E0DACE] dark:border-[#2D2A26] font-sans text-sm"
            >
                <button
                    dusk="tab-blogs"
                    class="pb-2.5 font-bold transition border-b-2 -mb-px flex items-center gap-2"
                    :class="
                        activeTab === 'blogs'
                            ? 'border-[#2C2825] dark:border-[#F5F2EB] text-[#1A1816] dark:text-[#F5F2EB]'
                            : 'border-transparent text-[#756D63] dark:text-[#9C9488] hover:text-[#2C2825] dark:hover:text-[#F5F2EB]'
                    "
                    @click="activeTab = 'blogs'"
                >
                    <span>{{ t('tabs.blogs') }}</span>
                    <span
                        class="text-xs px-2 py-0.5 rounded-full bg-[#EAE5DC] dark:bg-[#2A2723] text-[#4A443D] dark:text-[#DCD7CE]"
                        >{{ blogs.length }}</span
                    >
                </button>
                <button
                    dusk="tab-posts"
                    class="pb-2.5 font-bold transition border-b-2 -mb-px flex items-center gap-2"
                    :class="
                        activeTab === 'posts'
                            ? 'border-[#2C2825] dark:border-[#F5F2EB] text-[#1A1816] dark:text-[#F5F2EB]'
                            : 'border-transparent text-[#756D63] dark:text-[#9C9488] hover:text-[#2C2825] dark:hover:text-[#F5F2EB]'
                    "
                    @click="activeTab = 'posts'"
                >
                    <span>{{ t('tabs.posts') }}</span>
                    <span
                        class="text-xs px-2 py-0.5 rounded-full bg-[#EAE5DC] dark:bg-[#2A2723] text-[#4A443D] dark:text-[#DCD7CE]"
                        >{{ recentPosts.length }}</span
                    >
                </button>
            </div>

            <!-- Aba 1: Publicações Cadastradas com Selo de Alto Contraste para Ícones -->
            <div v-if="activeTab === 'blogs'" class="space-y-4">
                <div
                    v-if="blogs.length === 0"
                    class="text-center py-16 bg-white dark:bg-[#1C1A18] border border-[#E4DFD5] dark:border-[#2D2A26] text-[#756D63] dark:text-[#9C9488] font-sans text-sm"
                >
                    {{ t('blogs.empty') }}
                </div>

                <div
                    v-for="blog in blogs"
                    :key="blog.id"
                    class="bg-white dark:bg-[#1C1A18] border border-[#E4DFD5] dark:border-[#2D2A26] p-6 transition hover:border-[#D5CEC2] dark:hover:border-[#403B35]"
                >
                    <div class="flex flex-col sm:flex-row sm:items-start justify-between gap-4">
                        <!-- Identificação do Blog com Ícone em Selo de Alto Contraste -->
                        <div class="flex items-start gap-3.5 min-w-0">
                            <!-- Moldura com Fundo Claro e Borda Definida para Ícones Escuros / Transparentes -->
                            <div
                                class="relative w-11 h-11 rounded-lg border border-[#D5CEC2] dark:border-[#524B43] bg-white dark:bg-[#F5F2EB] p-1.5 flex items-center justify-center shrink-0 overflow-hidden shadow-xs ring-1 ring-black/5"
                            >
                                <span
                                    class="font-serif text-lg font-bold text-[#2C2825] select-none"
                                >
                                    {{ blog.title ? blog.title.charAt(0).toUpperCase() : 'B' }}
                                </span>
                                <img
                                    v-if="remoteIcons"
                                    :src="getFaviconUrl(blog.url)"
                                    :alt="blog.title"
                                    class="absolute inset-0 w-full h-full object-contain p-1.5 rounded-lg"
                                    loading="lazy"
                                    referrerpolicy="no-referrer"
                                    @error="hideImage"
                                />
                            </div>

                            <div class="min-w-0 flex-1">
                                <div class="flex items-center gap-2.5 flex-wrap">
                                    <a
                                        :href="`/blogs/${blog.id}`"
                                        rel="noopener noreferrer"
                                        class="text-xl font-normal text-[#1A1816] dark:text-[#F5F2EB] hover:underline truncate"
                                    >
                                        {{ blog.title }}
                                    </a>

                                    <span
                                        class="font-sans text-[10px] uppercase tracking-wider px-2 py-0.5 border"
                                        :class="
                                            blog.is_active
                                                ? 'border-[#2E6F40] dark:border-[#3B8A52] text-[#2E6F40] dark:text-[#6EE7B7] bg-[#F4F9F4] dark:bg-[#122E1B]'
                                                : 'border-[#948B80] dark:border-[#5A534B] text-[#948B80] dark:text-[#A8A096] bg-[#FAF8F5] dark:bg-[#201D1A]'
                                        "
                                    >
                                        {{ blog.is_active ? t('blogs.active') : t('blogs.paused') }}
                                    </span>
                                </div>

                                <p
                                    class="font-sans text-xs text-[#756D63] dark:text-[#9C9488] mt-1 truncate"
                                >
                                    {{ t('blogs.notify_to') }}
                                    <strong class="text-[#2C2825] dark:text-[#F5F2EB]">{{
                                        blog.notify_email
                                    }}</strong>
                                    <span class="mx-1">&bull;</span>
                                    <span
                                        >{{ t('blogs.checked') }}
                                        {{ formatRelative(blog.last_checked_at) }}</span
                                    >
                                    <span class="mx-1">&bull;</span>
                                    <span>{{
                                        t('blogs.articles_count', { count: blog.posts_count })
                                    }}</span>
                                </p>
                            </div>
                        </div>

                        <!-- Barra de Ações -->
                        <div
                            class="flex items-center gap-2 font-sans text-xs shrink-0 self-end sm:self-start"
                        >
                            <button
                                :disabled="busy.checking === blog.id"
                                class="px-3 py-1.5 border border-[#D5CEC2] dark:border-[#38342E] bg-[#FAF8F5] dark:bg-[#141210] hover:bg-white dark:hover:bg-[#25221E] text-[#2C2825] dark:text-[#EAE6DF] transition disabled:opacity-50"
                                :title="t('blogs.btn_check')"
                                @click="emit('checkNow', blog.id)"
                            >
                                {{
                                    busy.checking === blog.id
                                        ? t('blogs.btn_checking')
                                        : t('blogs.btn_check')
                                }}
                            </button>

                            <button
                                :disabled="busy.toggling === blog.id"
                                class="px-3 py-1.5 text-[#756D63] dark:text-[#9C9488] hover:text-[#1A1816] dark:hover:text-[#F5F2EB] transition"
                                @click="emit('toggle', blog.id)"
                            >
                                {{ blog.is_active ? t('blogs.btn_pause') : t('blogs.btn_resume') }}
                            </button>

                            <button
                                :disabled="busy.deleting === blog.id"
                                class="px-2.5 py-1.5 text-[#A32D2D] dark:text-[#F87171] hover:underline transition"
                                @click="emit('delete', blog)"
                            >
                                {{ t('blogs.btn_remove') }}
                            </button>
                        </div>
                    </div>

                    <!-- Último Post Registrado -->
                    <div
                        v-if="blog.latest_post"
                        class="mt-4 pt-3 border-t border-[#F0EBE3] dark:border-[#2A2723] font-sans text-xs"
                    >
                        <span
                            class="uppercase tracking-wider text-[10px] text-[#948B80] dark:text-[#7A7368] font-bold"
                        >
                            {{ t('blogs.latest_article') }}
                        </span>
                        <a
                            :href="`/posts/${blog.latest_post.id}/read`"
                            rel="noopener noreferrer"
                            class="block font-serif text-sm text-[#1A1816] dark:text-[#F5F2EB] hover:underline mt-0.5"
                        >
                            {{ blog.latest_post.title }}
                        </a>
                        <span class="text-[11px] text-[#948B80] dark:text-[#7A7368] block mt-0.5">
                            {{
                                t('blogs.published_at', {
                                    date: formatDate(blog.latest_post.published_at),
                                })
                            }}
                        </span>
                    </div>

                    <!-- Mensagem de Erro se houver -->
                    <div
                        v-if="blog.last_error"
                        class="mt-3 p-2 bg-[#FDF2F2] dark:bg-[#3D1414]/70 border border-[#F5C2C2] dark:border-[#EF4444]/40 text-xs font-sans text-[#A32D2D] dark:text-[#FECDD3]"
                    >
                        {{ t('blogs.error_prefix', { error: blog.last_error }) }}
                    </div>
                    <div
                        v-if="blog.failed_notifications_count > 0"
                        dusk="failed-notifications"
                        role="alert"
                        class="mt-3 p-2 bg-[#FDF2F2] dark:bg-[#3D1414]/70 border border-[#F5C2C2] dark:border-[#EF4444]/40 text-xs font-sans text-[#A32D2D] dark:text-[#FECDD3]"
                    >
                        {{
                            t('blogs.notifications_failed', {
                                count: blog.failed_notifications_count,
                            })
                        }}
                    </div>
                </div>
            </div>

            <!-- Aba 2: Artigos Recentes com Ícone em Selo de Alto Contraste -->
            <div v-if="activeTab === 'posts'" class="space-y-3">
                <div
                    v-if="recentPosts.length === 0"
                    class="text-center py-16 bg-white dark:bg-[#1C1A18] border border-[#E4DFD5] dark:border-[#2D2A26] text-[#756D63] dark:text-[#9C9488] font-sans text-sm"
                >
                    {{ t('posts.empty') }}
                </div>

                <div
                    v-for="post in recentPosts"
                    :key="post.id"
                    class="bg-white dark:bg-[#1C1A18] border border-[#E4DFD5] dark:border-[#2D2A26] p-5 transition hover:border-[#D5CEC2] dark:hover:border-[#403B35] flex items-start justify-between gap-4"
                >
                    <div class="flex items-start gap-3 min-w-0">
                        <!-- Mini Favicon do Blog no Artigo com Fundo em Alto Contraste -->
                        <div
                            v-if="post.blog"
                            class="relative w-6 h-6 rounded border border-[#D5CEC2] dark:border-[#524B43] bg-white dark:bg-[#F5F2EB] p-0.5 flex items-center justify-center shrink-0 mt-0.5 overflow-hidden shadow-2xs"
                        >
                            <span
                                class="font-serif text-[10px] font-bold text-[#2C2825] select-none"
                            >
                                {{ post.blog.title.charAt(0).toUpperCase() }}
                            </span>
                            <img
                                v-if="remoteIcons"
                                :src="getFaviconUrl(post.blog.url)"
                                :alt="post.blog.title"
                                class="absolute inset-0 w-full h-full object-contain p-0.5 rounded"
                                loading="lazy"
                                referrerpolicy="no-referrer"
                                @error="hideImage"
                            />
                        </div>

                        <div class="min-w-0">
                            <div
                                class="font-sans text-xs text-[#756D63] dark:text-[#9C9488] flex items-center gap-2 flex-wrap mb-1"
                            >
                                <span
                                    v-if="post.blog"
                                    class="font-bold text-[#2C2825] dark:text-[#F5F2EB]"
                                >
                                    {{ post.blog.title }}
                                </span>
                                <span>&bull;</span>
                                <span>{{ formatDate(post.published_at) }}</span>
                                <span
                                    v-if="post.notified_at"
                                    class="text-[10px] uppercase font-mono px-1.5 py-0.2 bg-[#F2F7F2] dark:bg-[#122E1B] text-[#2E6F40] dark:text-[#6EE7B7] border border-[#CDE5D1] dark:border-[#1E4D2B]"
                                >
                                    ✉ {{ t('posts.notified') }}
                                </span>
                                <span
                                    v-else-if="post.notification_error"
                                    dusk="notification-failed"
                                    class="text-[10px] uppercase font-mono px-1.5 py-0.2 bg-[#FDF2F2] dark:bg-[#3D1414] text-[#A32D2D] dark:text-[#FECDD3] border border-[#F5C2C2] dark:border-[#EF4444]/40"
                                >
                                    ✉ {{ t('posts.notification_failed') }}
                                </span>
                            </div>

                            <a
                                :href="`/posts/${post.id}/read`"
                                rel="noopener noreferrer"
                                class="block font-serif text-base text-[#1A1816] dark:text-[#F5F2EB] hover:underline"
                            >
                                {{ post.title }}
                            </a>
                        </div>
                    </div>

                    <a
                        :href="`/posts/${post.id}/read`"
                        rel="noopener noreferrer"
                        class="font-sans text-xs px-3 py-1.5 border border-[#D5CEC2] dark:border-[#38342E] bg-[#FAF8F5] dark:bg-[#141210] hover:bg-white dark:hover:bg-[#25221E] text-[#2C2825] dark:text-[#EAE6DF] shrink-0 transition"
                    >
                        {{ t('posts.read_more') }}
                    </a>
                </div>
            </div>

            <!-- Rodapé Explicativo -->
            <footer
                class="pt-8 border-t border-[#EAE5DC] dark:border-[#2A2723] text-center font-sans text-xs text-[#948B80] dark:text-[#7A7368] space-y-1"
            >
                <p>{{ t('footer.title') }}</p>
                <p>
                    {{ t('footer.command_info') }}
                    <code
                        class="text-[#2C2825] dark:text-[#DCD7CE] bg-[#EFEBE4] dark:bg-[#201D1A] px-1.5 py-0.5 rounded"
                        >php artisan blogs:check</code
                    >
                </p>
            </footer>
        </main>
    </div>
</template>
