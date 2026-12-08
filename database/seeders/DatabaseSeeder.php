<?php

namespace Database\Seeders;

use App\Models\Blog;
use App\Models\User;
use App\Services\FeedException;
use App\Services\FeedService;
use Illuminate\Database\Seeder;

class DatabaseSeeder extends Seeder
{
    /**
     * Seed the application's database with generic tech blogs.
     */
    public function run(FeedService $feedService): void
    {
        $owner = User::query()->where('is_owner', true)->first();
        if ($owner === null) {
            return;
        }

        $blogs = [
            [
                'title' => 'Laravel News',
                'url' => 'https://laravel-news.com',
                'feed_url' => 'https://feed.laravel-news.com/',
                'is_active' => true,
            ],
            [
                'title' => 'The GitHub Blog',
                'url' => 'https://github.blog',
                'feed_url' => 'https://github.blog/feed/',
                'is_active' => true,
            ],
            [
                'title' => 'Mozilla Hacks',
                'url' => 'https://hacks.mozilla.org',
                'feed_url' => 'https://hacks.mozilla.org/feed/',
                'is_active' => true,
            ],
        ];

        foreach ($blogs as $data) {
            $blog = Blog::firstOrCreate(
                ['feed_url' => $data['feed_url'], 'notify_email' => $owner->email],
                $data,
            );
            if (! $blog->wasRecentlyCreated) {
                continue;
            }

            try {
                $feedService->checkBlog($blog);
            } catch (FeedException) {
                // The first successful scheduled check will archive the feed.
            }
        }
    }
}
