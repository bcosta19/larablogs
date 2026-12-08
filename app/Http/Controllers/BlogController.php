<?php

namespace App\Http\Controllers;

use App\Models\Blog;
use App\Models\BlogPost;
use App\Models\MailSetting;
use App\Services\FeedException;
use App\Services\FeedService;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Inertia\Inertia;
use Inertia\Response;

class BlogController extends Controller
{
    /**
     * Renderiza a página única do Larablogs com a lista de blogs e novidades.
     */
    public function index(): Response
    {
        $blogs = Blog::query()
            ->withCount('posts')
            ->withCount(['posts as failed_notifications_count' => fn ($query) => $query->whereNotNull('notification_error')])
            ->with(['latestPost'])
            ->latest('id')
            ->get();

        $recentPosts = BlogPost::query()
            ->with('blog:id,title,url')
            ->latest('published_at')
            ->take(12)
            ->get();

        $stats = [
            'total_blogs' => Blog::count(),
            'active_blogs' => Blog::where('is_active', true)->count(),
            'total_posts' => BlogPost::count(),
        ];

        return Inertia::render('Welcome', [
            'blogs' => $blogs,
            'recentPosts' => $recentPosts,
            'stats' => $stats,
            'mailSettingsAvailable' => MailSettingsController::available(request()),
            'mailSettings' => MailSetting::query()->first()?->only(['provider', 'from_address']),
        ]);
    }

    /**
     * Cadastra um novo blog para monitoramento.
     */
    public function store(Request $request, FeedService $feedService): RedirectResponse
    {
        $validated = $request->validate([
            'url' => ['required', 'string', 'max:500'],
            'notify_email' => ['required', 'email', 'max:255'],
            'title' => ['nullable', 'string', 'max:255'],
        ], [
            'url.required' => __('Enter the blog or feed URL.'),
            'notify_email.required' => __('Enter an email address for notifications.'),
            'notify_email.email' => __('Enter a valid email address.'),
        ]);

        $rawUrl = trim($validated['url']);
        if (! preg_match('~^https?://~i', $rawUrl)) {
            $rawUrl = 'https://'.$rawUrl;
        }

        try {
            $discovered = $feedService->discoverFeed($rawUrl);
        } catch (FeedException $e) {
            return back()->withErrors(['url' => $e->getMessage()])->withInput();
        }

        $title = ! empty($validated['title']) ? trim($validated['title']) : $discovered['title'];
        $blog = Blog::query()->firstOrCreate([
            'feed_url' => $discovered['feed_url'],
            'notify_email' => $validated['notify_email'],
        ], [
            'title' => $title,
            'url' => $discovered['website_url'] ?: $rawUrl,
            'is_active' => true,
            'locale' => app()->getLocale(),
        ]);

        if (! $blog->wasRecentlyCreated) {
            return back()->withErrors([
                'url' => __('This feed is already subscribed for this email address.'),
            ])->withInput();
        }

        // Faz uma sincronização inicial de baseline (sem notificar os posts históricos)
        try {
            $baseline = $feedService->checkBlog($blog, notify: false);
            $msg = __('Added :blog. Archived posts: :count.', ['blog' => $blog->title, 'count' => $baseline['new_posts_count']]);
        } catch (FeedException) {
            $msg = __('Added :blog. Its first successful check will archive existing posts.', ['blog' => $blog->title]);
        }

        return redirect()->route('home')->with('success', $msg);
    }

    /**
     * Força a verificação imediata do feed do blog.
     */
    public function check(Blog $blog, FeedService $feedService): RedirectResponse
    {
        try {
            $result = $feedService->checkBlog($blog, notify: true);
            $newCount = $result['new_posts_count'];

            if ($newCount > 0) {
                return back()->with('success', __('New posts found in :blog: :count.', ['blog' => $blog->title, 'count' => $newCount]));
            }

            return back()->with('info', __('No new posts in :blog.', ['blog' => $blog->title]));
        } catch (FeedException $e) {
            return back()->with('error', __('Could not check :blog. :reason', ['blog' => $blog->title, 'reason' => $e->getMessage()]));
        }
    }

    /**
     * Alterna o status ativo/pausado do monitoramento do blog.
     */
    public function toggle(Blog $blog): RedirectResponse
    {
        $blog->is_active = ! $blog->is_active;
        $blog->save();

        $message = $blog->is_active ? __('Resumed :blog.', ['blog' => $blog->title]) : __('Paused :blog.', ['blog' => $blog->title]);

        return back()->with('success', $message);
    }

    /**
     * Remove o blog e suas postagens associadas.
     */
    public function destroy(Blog $blog): RedirectResponse
    {
        $title = $blog->title;
        $blog->delete();

        return back()->with('success', __('Removed :blog and its history.', ['blog' => $title]));
    }
}
