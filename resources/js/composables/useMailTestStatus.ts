import { onMounted, onUnmounted, ref } from 'vue';

export type MailTestStatus = 'idle' | 'pending' | 'sent' | 'failed' | 'unknown';

interface TrackedTest {
    id: string;
    started: number;
}

const STORAGE_KEY = 'larablogs_mail_test';
// The job makes three attempts with a 60 s timeout and 60 s between them: about five minutes
// in the worst case, plus the time the worker takes to pick it up.
const DEADLINE_MS = 6 * 60_000;
const REQUEST_TIMEOUT_MS = 10_000;

const readTracked = (): TrackedTest | null => {
    try {
        const value = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? 'null');
        return typeof value?.id === 'string' && typeof value.started === 'number' ? value : null;
    } catch {
        return null;
    }
};

/**
 * Follows a queued test email until the job reaches a final state, across reloads and visits.
 */
export function useMailTestStatus() {
    const status = ref<MailTestStatus>('idle');
    let current: TrackedTest | null = null;
    let timer: number | undefined;
    let request: AbortController | undefined;

    const stop = () => {
        current = null;
        clearTimeout(timer);
        request?.abort();
    };

    const finish = (result: MailTestStatus) => {
        stop();
        status.value = result;
        localStorage.removeItem(STORAGE_KEY);
    };

    const poll = async (test: TrackedTest) => {
        const controller = new AbortController();
        request = controller;
        const timeout = window.setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
        let result: unknown;
        try {
            const response = await fetch(`/settings/mail/test/${encodeURIComponent(test.id)}`, {
                headers: { Accept: 'application/json' },
                signal: controller.signal,
            });
            result =
                response.status === 404 ? 'unknown' : response.ok && (await response.json()).status;
        } catch {
            // Slow or failed requests are retried until the deadline.
        } finally {
            clearTimeout(timeout);
        }
        if (current !== test) return;
        if (result === 'sent' || result === 'failed' || result === 'unknown') return finish(result);

        const elapsed = Date.now() - test.started;
        if (elapsed >= DEADLINE_MS) return finish('unknown');
        timer = window.setTimeout(() => void poll(test), elapsed < 30_000 ? 2_000 : 10_000);
    };

    const follow = (test: TrackedTest) => {
        stop();
        current = test;
        status.value = 'pending';
        void poll(test);
    };

    onMounted(() => {
        const saved = readTracked();
        if (saved) follow(saved);
    });
    onUnmounted(stop);

    return {
        status,
        /** Marks a new test as sending before the server answers. */
        begin: () => {
            finish('pending');
        },
        /** Polls the queued test; a missing id means the outcome cannot be followed. */
        track: (id: string | undefined) => {
            if (!id) return finish('unknown');
            const test = { id, started: Date.now() };
            localStorage.setItem(STORAGE_KEY, JSON.stringify(test));
            follow(test);
        },
        cancel: () => finish('idle'),
    };
}
