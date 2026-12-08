<?php

namespace App\Jobs;

use App\Models\BlogPost;
use App\Notifications\NewBlogPostNotification;
use App\Services\MailSettings;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Facades\Notification;
use RuntimeException;
use Throwable;

class NotifyBlogPost implements ShouldQueue
{
    use Queueable;

    public int $tries = 3;

    public int $backoff = 60;

    private const DELIVERY_FAILED = 'Article notification could not be delivered.';

    public function __construct(public int $postId) {}

    public function handle(MailSettings $settings): void
    {
        $post = BlogPost::query()->with('blog')->find($this->postId);
        if ($post === null || $post->notified_at !== null || ! $post->blog->is_active) {
            return;
        }

        try {
            if (! $settings->configure() && app()->isProduction()) {
                throw new RuntimeException('Mail settings are missing.');
            }

            Notification::route('mail', $post->blog->notify_email)
                ->notify((new NewBlogPostNotification($post->blog, $post))->locale($post->blog->locale));
        } catch (Throwable) {
            // SMTP exceptions may contain addresses or provider response details.
            throw new RuntimeException(self::DELIVERY_FAILED);
        }

        $post->update(['notified_at' => now(), 'notification_error' => null]);
    }

    public function failed(?Throwable $exception): void
    {
        BlogPost::query()->whereKey($this->postId)->whereNull('notified_at')
            ->update(['notification_error' => self::DELIVERY_FAILED]);
        Log::error(self::DELIVERY_FAILED, ['post_id' => $this->postId]);
    }
}
