<script setup lang="ts">
import { useForm } from '@inertiajs/vue3';
import { useMailTestStatus } from '@/composables/useMailTestStatus';
import { injectI18n } from '@/i18n';

const props = defineProps<{
    fromAddress: string | null;
}>();

const { currentLocale, t } = injectI18n();

const mailForm = useForm({
    provider: 'resend',
    api_key: '',
    from_address: props.fromAddress ?? 'onboarding@resend.dev',
});
const saveMailSettings = () => {
    mailForm.post('/settings/mail', {
        errorBag: 'mailSettings',
        preserveScroll: true,
        onSuccess: () => mailForm.reset('api_key'),
    });
};

const mailTestForm = useForm({ recipient: '', locale: currentLocale.value });
const { status: mailTestStatus, begin, track, cancel } = useMailTestStatus();
const sendMailTest = () => {
    begin();
    mailTestForm.locale = currentLocale.value;
    mailTestForm.post('/settings/mail/test', {
        errorBag: 'mailTest',
        preserveScroll: true,
        onError: cancel,
        onSuccess: (response) => {
            track((response.props.flash as { mail_test_id?: string }).mail_test_id);
        },
    });
};
</script>

<template>
    <details class="theme-submenu">
        <summary dusk="mail-menu">{{ t('mail.title') }}</summary>
        <form class="theme-picker" @submit.prevent="saveMailSettings">
            <label for="mail-provider">{{ t('mail.provider') }}</label>
            <select id="mail-provider" v-model="mailForm.provider">
                <option value="resend">Resend</option>
            </select>
            <label for="mail-key">{{ t('mail.key') }}</label>
            <input
                id="mail-key"
                v-model="mailForm.api_key"
                type="password"
                autocomplete="new-password"
                required
            />
            <span v-if="mailForm.errors.api_key">{{ t(mailForm.errors.api_key) }}</span>
            <label for="mail-from">{{ t('mail.from') }}</label>
            <input
                id="mail-from"
                v-model="mailForm.from_address"
                type="email"
                required
                placeholder="onboarding@resend.dev"
            />
            <span v-if="mailForm.errors.from_address">{{ t(mailForm.errors.from_address) }}</span>
            <p>{{ t('mail.help') }}</p>
            <button dusk="mail-save" type="submit" :disabled="mailForm.processing">
                {{ t('mail.save') }}
            </button>
        </form>
        <form class="theme-picker" @submit.prevent="sendMailTest">
            <label for="mail-recipient">{{ t('mail.recipient') }}</label>
            <input id="mail-recipient" v-model="mailTestForm.recipient" type="email" required />
            <span v-if="mailTestForm.errors.recipient" role="alert">{{
                t(mailTestForm.errors.recipient)
            }}</span>
            <p v-if="mailTestStatus !== 'idle'" role="status">
                {{ t(`mail.status_${mailTestStatus}`) }}
            </p>
            <button
                dusk="mail-test"
                type="submit"
                :disabled="mailTestForm.processing || mailTestStatus === 'pending'"
            >
                {{ t('mail.send_test') }}
            </button>
        </form>
    </details>
</template>
