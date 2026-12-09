<?php

use App\Models\Blog;
use App\Models\BlogPost;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

test('duplicate subscriptions are merged before the unique index is created', function () {
    // Recreate the schema of releases that had no unique subscription index.
    Schema::table('blogs', fn (Blueprint $table) => $table->dropUnique(['feed_url', 'notify_email']));
    $subscription = ['title' => 'Blog', 'url' => 'https://example.com', 'feed_url' => 'https://example.com/feed', 'notify_email' => 'reader@example.com'];
    $keeper = Blog::create([...$subscription, 'is_active' => false]);
    $duplicate = Blog::create([...$subscription, 'is_active' => true]);
    $other = Blog::create([...$subscription, 'notify_email' => 'other@example.com']);
    $post = ['title' => 'Post', 'url' => 'https://example.com/post'];
    $shared = BlogPost::create([...$post, 'blog_id' => $keeper->id, 'guid' => 'shared']);
    BlogPost::create([...$post, 'blog_id' => $duplicate->id, 'guid' => 'shared', 'notified_at' => '2026-12-01 10:00:00']);
    $moved = BlogPost::create([...$post, 'blog_id' => $duplicate->id, 'guid' => 'only-in-duplicate']);

    (require database_path('migrations/2026_12_08_230001_track_feed_baseline_and_delivery.php'))->mergeDuplicateSubscriptions();

    expect(Blog::query()->pluck('id')->all())->toBe([$keeper->id, $other->id])
        ->and($keeper->fresh()->is_active)->toBeTrue()
        ->and($shared->fresh()->notified_at?->toDateTimeString())->toBe('2026-12-01 10:00:00')
        ->and($moved->fresh()->blog_id)->toBe($keeper->id)
        ->and(BlogPost::count())->toBe(2);
    Schema::table('blogs', fn (Blueprint $table) => $table->unique(['feed_url', 'notify_email']));
});
