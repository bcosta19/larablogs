<script setup lang="ts">
import { ref } from 'vue';
import { injectI18n } from '@/i18n';
import type { DashboardThemeEmits, DashboardThemeProps } from '@/types';

defineProps<DashboardThemeProps>();
const emit = defineEmits<DashboardThemeEmits>();

const { t, formatDate, formatRelative } = injectI18n();
const activeTab = ref<'blogs' | 'posts'>('blogs');
</script>

<template>
    <div
        class="min-h-screen bg-[#FFFDF0] text-[#111827] font-sans selection:bg-[#FACC15] selection:text-black p-4 sm:p-8"
    >
        <div class="max-w-4xl mx-auto space-y-8">
            <!-- Header Neo-Brutalista -->
            <header
                class="border-[3px] border-black bg-[#FDE047] p-6 shadow-[5px_5px_0px_0px_#000] flex flex-col sm:flex-row sm:items-center justify-between gap-4"
            >
                <div>
                    <div
                        class="inline-block bg-black text-white px-2 py-0.5 text-xs font-black uppercase tracking-wider mb-1"
                    >
                        RSS Radar v1
                    </div>
                    <h1 class="text-3xl sm:text-4xl font-black tracking-tight text-black">
                        LARABLOGS!
                    </h1>
                    <p class="text-xs font-bold text-black/80 mt-1">
                        {{ t('header.subtitle') }}
                    </p>
                </div>

                <div class="flex items-center gap-3">
                    <div
                        class="border-2 border-black bg-white px-3 py-1.5 shadow-[3px_3px_0px_0px_#000] text-xs font-black uppercase"
                    >
                        {{ stats.active_blogs }} {{ t('stats.active') }}
                    </div>
                    <div
                        class="border-2 border-black bg-[#A7F3D0] px-3 py-1.5 shadow-[3px_3px_0px_0px_#000] text-xs font-black uppercase"
                    >
                        {{ stats.total_posts }} {{ t('stats.articles') }}
                    </div>
                </div>
            </header>

            <!-- Alerts Neo-Brutalistas -->
            <div
                v-if="flash.success"
                class="border-[3px] border-black bg-[#BBF7D0] p-4 shadow-[4px_4px_0px_0px_#000] text-xs font-black"
            >
                🎉 {{ flash.success }}
            </div>
            <div
                v-if="flash.error"
                class="border-[3px] border-black bg-[#FECDD3] p-4 shadow-[4px_4px_0px_0px_#000] text-xs font-black"
            >
                💥 {{ flash.error }}
            </div>
            <div
                v-if="flash.info"
                class="border-[3px] border-black bg-[#BAE6FD] p-4 shadow-[4px_4px_0px_0px_#000] text-xs font-black"
            >
                ℹ {{ flash.info }}
            </div>

            <!-- Form Card Neo-Brutalista -->
            <section class="border-[3px] border-black bg-white p-6 shadow-[6px_6px_0px_0px_#000]">
                <h2 class="text-lg font-black uppercase tracking-wide mb-1">
                    {{ t('form.title') }}
                </h2>
                <p class="text-xs font-medium text-slate-600 mb-5">
                    {{ t('form.subtitle') }}
                </p>

                <form class="space-y-4" @submit.prevent="emit('submit')">
                    <div class="grid grid-cols-1 md:grid-cols-12 gap-3">
                        <div class="md:col-span-5">
                            <label class="block text-xs font-black uppercase mb-1">{{
                                t('form.url_label')
                            }}</label>
                            <input
                                :value="form.url"
                                type="text"
                                placeholder="https://..."
                                class="w-full border-2 border-black bg-[#F8FAFC] px-3 py-2 text-xs font-bold focus:bg-white focus:outline-none shadow-[2px_2px_0px_0px_#000]"
                                @input="
                                    emit(
                                        'updateForm',
                                        'url',
                                        ($event.target as HTMLInputElement).value,
                                    )
                                "
                            />
                            <p v-if="form.errors.url" class="text-xs text-rose-600 font-bold mt-1">
                                {{ form.errors.url }}
                            </p>
                        </div>

                        <div class="md:col-span-4">
                            <label class="block text-xs font-black uppercase mb-1">{{
                                t('form.email_label')
                            }}</label>
                            <input
                                :value="form.notify_email"
                                type="email"
                                :placeholder="t('form.email_placeholder')"
                                class="w-full border-2 border-black bg-[#F8FAFC] px-3 py-2 text-xs font-bold focus:bg-white focus:outline-none shadow-[2px_2px_0px_0px_#000]"
                                @input="
                                    emit(
                                        'updateForm',
                                        'notify_email',
                                        ($event.target as HTMLInputElement).value,
                                    )
                                "
                            />
                            <p
                                v-if="form.errors.notify_email"
                                class="text-xs text-rose-600 font-bold mt-1"
                            >
                                {{ form.errors.notify_email }}
                            </p>
                        </div>

                        <div class="md:col-span-3">
                            <label class="block text-xs font-black uppercase mb-1">{{
                                t('form.title_label')
                            }}</label>
                            <input
                                :value="form.title"
                                type="text"
                                :placeholder="t('form.title_placeholder')"
                                class="w-full border-2 border-black bg-[#F8FAFC] px-3 py-2 text-xs font-bold focus:bg-white focus:outline-none shadow-[2px_2px_0px_0px_#000]"
                                @input="
                                    emit(
                                        'updateForm',
                                        'title',
                                        ($event.target as HTMLInputElement).value,
                                    )
                                "
                            />
                        </div>
                    </div>

                    <div
                        class="flex flex-col sm:flex-row sm:items-center justify-between gap-4 pt-2"
                    >
                        <div class="flex items-center gap-2 text-xs font-bold">
                            <span>{{ t('form.suggestions') }}</span>
                            <button
                                type="button"
                                class="underline hover:bg-[#FEF08A] px-1"
                                @click="emit('prefill', 'Laravel News', 'https://laravel-news.com')"
                            >
                                Laravel News
                            </button>
                            <button
                                type="button"
                                class="underline hover:bg-[#FEF08A] px-1"
                                @click="emit('prefill', 'Overreacted', 'https://overreacted.io')"
                            >
                                Overreacted
                            </button>
                        </div>

                        <button
                            type="submit"
                            :disabled="form.processing"
                            class="px-6 py-2.5 border-[2.5px] border-black bg-[#F43F5E] hover:bg-[#E11D48] text-white font-black text-xs uppercase tracking-wider shadow-[4px_4px_0px_0px_#000] active:translate-x-[2px] active:translate-y-[2px] active:shadow-[2px_2px_0px_0px_#000] transition disabled:opacity-50"
                        >
                            {{ form.processing ? t('form.submitting') : t('form.submit') }}
                        </button>
                    </div>
                </form>
            </section>

            <!-- Tabs Neo-Brutalistas -->
            <div class="flex gap-2 text-xs font-black uppercase">
                <button
                    class="px-4 py-2 border-[2.5px] border-black shadow-[3px_3px_0px_0px_#000] transition"
                    :class="
                        activeTab === 'blogs'
                            ? 'bg-[#38BDF8] text-black translate-x-[1px] translate-y-[1px]'
                            : 'bg-white hover:bg-[#F1F5F9]'
                    "
                    @click="activeTab = 'blogs'"
                >
                    {{ t('tabs.blogs') }} ({{ blogs.length }})
                </button>
                <button
                    class="px-4 py-2 border-[2.5px] border-black shadow-[3px_3px_0px_0px_#000] transition"
                    :class="
                        activeTab === 'posts'
                            ? 'bg-[#38BDF8] text-black translate-x-[1px] translate-y-[1px]'
                            : 'bg-white hover:bg-[#F1F5F9]'
                    "
                    @click="activeTab = 'posts'"
                >
                    {{ t('tabs.posts') }} ({{ recentPosts.length }})
                </button>
            </div>

            <!-- Lista de Blogs Neo-Brutalista -->
            <div v-if="activeTab === 'blogs'" class="grid grid-cols-1 md:grid-cols-2 gap-4">
                <div
                    v-if="blogs.length === 0"
                    class="col-span-2 border-[3px] border-black border-dashed bg-white p-10 text-center text-xs font-black uppercase"
                >
                    {{ t('blogs.empty') }}
                </div>

                <div
                    v-for="blog in blogs"
                    :key="blog.id"
                    class="border-[3px] border-black bg-white p-5 shadow-[4px_4px_0px_0px_#000] flex flex-col justify-between"
                >
                    <div>
                        <div class="flex items-start justify-between gap-2">
                            <div>
                                <a
                                    :href="`/blogs/${blog.id}`"
                                    class="text-base font-black hover:underline block"
                                >
                                    {{ blog.title }}
                                </a>
                                <span
                                    class="text-[11px] font-bold text-slate-500 truncate block mt-0.5"
                                >
                                    ✉ {{ blog.notify_email }}
                                </span>
                            </div>
                            <span
                                class="text-[10px] font-black uppercase border-2 border-black px-2 py-0.5 shadow-[2px_2px_0px_0px_#000]"
                                :class="blog.is_active ? 'bg-[#86EFAC]' : 'bg-[#E2E8F0]'"
                            >
                                {{ blog.is_active ? t('blogs.active') : t('blogs.paused') }}
                            </span>
                        </div>

                        <div
                            v-if="blog.latest_post"
                            class="mt-3 p-2.5 border-2 border-black bg-[#FEF9C3] text-xs"
                        >
                            <span class="text-[10px] font-black uppercase block">{{
                                t('blogs.latest_article')
                            }}</span>
                            <a
                                :href="`/posts/${blog.latest_post.id}/read`"
                                class="font-bold underline line-clamp-1"
                            >
                                {{ blog.latest_post.title }}
                            </a>
                        </div>
                        <p
                            v-if="blog.failed_notifications_count > 0"
                            dusk="failed-notifications"
                            role="alert"
                            class="mt-3 p-2.5 border-2 border-black bg-[#FECDD3] text-xs font-black"
                        >
                            💥
                            {{
                                t('blogs.notifications_failed', {
                                    count: blog.failed_notifications_count,
                                })
                            }}
                        </p>
                    </div>

                    <div
                        class="mt-4 pt-3 border-t-2 border-black flex items-center justify-between text-xs font-black"
                    >
                        <span class="text-slate-500 text-[10px]"
                            >{{ t('blogs.checked') }}
                            {{ formatRelative(blog.last_checked_at) }}</span
                        >

                        <div class="flex items-center gap-2">
                            <button
                                :disabled="busy.checking === blog.id"
                                class="px-2.5 py-1 border-2 border-black bg-[#E0E7FF] hover:bg-[#C7D2FE] shadow-[2px_2px_0px_0px_#000] text-[11px]"
                                @click="emit('checkNow', blog.id)"
                            >
                                {{ busy.checking === blog.id ? '...' : t('blogs.btn_check') }}
                            </button>
                            <button
                                :disabled="busy.toggling === blog.id"
                                class="px-2 py-1 text-slate-700 hover:underline text-[11px]"
                                @click="emit('toggle', blog.id)"
                            >
                                {{ blog.is_active ? t('blogs.btn_pause') : t('blogs.btn_resume') }}
                            </button>
                            <button
                                :disabled="busy.deleting === blog.id"
                                class="px-2 py-1 text-rose-600 hover:underline text-[11px]"
                                @click="emit('delete', blog)"
                            >
                                {{ t('blogs.btn_remove') }}
                            </button>
                        </div>
                    </div>
                </div>
            </div>

            <!-- Posts Neo-Brutalista -->
            <div v-if="activeTab === 'posts'" class="space-y-3">
                <div
                    v-for="post in recentPosts"
                    :key="post.id"
                    class="border-[2.5px] border-black bg-white p-4 shadow-[3px_3px_0px_0px_#000] flex items-center justify-between gap-4 text-xs"
                >
                    <div>
                        <div class="flex items-center gap-2 mb-1">
                            <span
                                v-if="post.blog"
                                class="font-black bg-[#FDE047] border border-black px-1.5 py-0.2"
                            >
                                {{ post.blog.title }}
                            </span>
                            <span class="text-slate-500 font-bold">{{
                                formatDate(post.published_at)
                            }}</span>
                            <span
                                v-if="post.notification_error"
                                dusk="notification-failed"
                                class="font-black uppercase bg-[#FECDD3] border border-black px-1.5 py-0.2"
                            >
                                {{ t('posts.notification_failed') }}
                            </span>
                        </div>
                        <a
                            :href="`/posts/${post.id}/read`"
                            class="font-black text-sm hover:underline block"
                        >
                            {{ post.title }}
                        </a>
                    </div>
                    <a
                        :href="`/posts/${post.id}/read`"
                        class="border-2 border-black bg-[#C4B5FD] px-3 py-1.5 font-black uppercase shadow-[2px_2px_0px_0px_#000] hover:bg-[#A78BFA] shrink-0"
                    >
                        {{ t('posts.open') }}
                    </a>
                </div>
            </div>
        </div>
    </div>
</template>
