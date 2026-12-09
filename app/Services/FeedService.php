<?php

namespace App\Services;

use App\Jobs\NotifyBlogPost;
use App\Models\Blog;
use DOMDocument;
use Exception;
use Illuminate\Http\Client\Response;
use InvalidArgumentException;

class FeedService
{
    private const ACCEPT = 'application/rss+xml,application/atom+xml,application/xml,text/html,application/xhtml+xml';

    private const MAX_BYTES = 4 * 1024 * 1024;

    public function __construct(private PublicHttp $http, private FeedParser $parser) {}

    /** @return array{title: string, feed_url: string, website_url: string} */
    public function discoverFeed(string $url): array
    {
        $deadline = PublicHttp::now() + 20;
        $page = $this->download($url, $deadline);
        $url = $page['url'];
        $body = $page['response']->body();
        $type = strtolower($page['response']->header('Content-Type'));
        $fallback = (string) parse_url($url, PHP_URL_HOST);
        if (! str_contains($type, 'xhtml') && (preg_match('~(?:xml|rss|atom)~', $type)
            || preg_match('~^\s*(?:<\?xml\b|<(?:[\w.-]+:)?(?:rss|feed)\b)~i', $body))) {
            $feed = $this->parser->parse($body, $url);

            return ['title' => $feed['title'] ?: $fallback, 'feed_url' => $url, 'website_url' => $feed['website_url'] ?: $url];
        }

        $doc = new DOMDocument;
        $candidates = [];
        $title = '';
        $base = $url;
        if ($body !== '' && $doc->loadHTML('<?xml encoding="UTF-8">'.$body, LIBXML_NONET | LIBXML_NOERROR | LIBXML_NOWARNING)) {
            $title = trim($doc->getElementsByTagName('title')->item(0)->textContent ?? '');
            if ($href = $doc->getElementsByTagName('base')->item(0)?->getAttribute('href')) {
                $base = $this->resolveCandidate($url, $href) ?? $url;
            }
            foreach ($doc->getElementsByTagName('link') as $element) {
                if (count($candidates) >= 4) {
                    break;
                }
                $type = strtolower($element->getAttribute('type'));
                $rel = preg_split('/\s+/', strtolower($element->getAttribute('rel')));
                if (in_array('alternate', $rel ?: [], true) && in_array($type, ['application/rss+xml', 'application/atom+xml', 'application/xml', 'text/xml'], true)) {
                    $candidate = $this->resolveCandidate($base, $element->getAttribute('href'));
                    if ($candidate !== null && $candidate !== $url) {
                        $candidates[$candidate] = true;
                    }
                }
            }
        }

        $prefix = rtrim((string) parse_url($url, PHP_URL_PATH), '/');
        foreach (['/feed', '/rss', '/rss.xml', '/feed.xml', '/atom.xml', '/index.xml'] as $path) {
            foreach ([$prefix.$path, $path] as $reference) {
                $candidate = PublicHttp::resolve($url, $reference);
                if ($candidate !== $url) {
                    $candidates[$candidate] = true;
                }
            }
        }
        foreach (array_keys($candidates) as $candidate) {
            if (PublicHttp::now() >= $deadline) {
                break;
            }
            try {
                $download = $this->download($candidate, $deadline);
                $feed = $this->parser->parse($download['response']->body(), $download['url']);

                return [
                    'title' => $title ?: ($feed['title'] ?: $fallback),
                    'feed_url' => $download['url'],
                    'website_url' => $url,
                ];
            } catch (FeedException) {
                continue;
            }
        }

        throw new FeedException(__('No valid RSS or Atom feed was found.'));
    }

    private function resolveCandidate(string $base, string $href): ?string
    {
        $href = trim($href);
        if ($href === '') {
            return null;
        }
        try {
            return PublicHttp::resolve($base, $href);
        } catch (InvalidArgumentException) {
            return null;
        }
    }

    /** @return array{url: string, response: Response} */
    private function download(string $url, float $deadline): array
    {
        try {
            $result = $this->http->get($url, self::ACCEPT, self::MAX_BYTES, $deadline);
        } catch (Exception) {
            throw new FeedException(__('The site could not be reached over public HTTP or HTTPS.'));
        }
        $response = $result['response'];
        if (! $response->successful()) {
            throw new FeedException(__('The site returned HTTP :status.', ['status' => $response->status()]));
        }

        return $result;
    }

    public function checkBlog(Blog $blog): int
    {
        TransactionalQueue::ensureSharesConnection($blog->getConnection());

        try {
            $download = $this->download($blog->feed_url, PublicHttp::now() + 15);
            $parsed = $this->parser->parse($download['response']->body(), $download['url']);

            return $blog->getConnection()->transaction(function () use ($blog, $parsed): int {
                $current = Blog::query()->find($blog->id);
                // A concurrent check already archived the first snapshot. Do not treat this older snapshot as new.
                if ($current === null || ($blog->baselined_at === null && $current->baselined_at !== null)) {
                    return 0;
                }
                $shouldNotify = $current->baselined_at !== null && $current->is_active;
                $newPosts = 0;
                $legacyShares = array_count_values(array_filter(array_column($parsed['items'], 'legacy_guid')));

                foreach ($parsed['items'] as $item) {
                    // Adopt the archived row once when an older parser truncated or derived its ID.
                    if ($item['legacy_guid'] !== null && ! $current->posts()->where('guid', $item['guid'])->exists()) {
                        $legacy = $current->posts()->where('guid', $item['legacy_guid']);
                        // Several items can share one truncated ID; only the one with the archived link may adopt it.
                        if ($legacyShares[$item['legacy_guid']] > 1) {
                            $legacy->where('url', $item['url']);
                        }
                        $legacy->update(['guid' => $item['guid']]);
                    }
                    $post = $current->posts()->firstOrCreate(['guid' => $item['guid']], [
                        'title' => $item['title'],
                        'url' => $item['url'],
                        'published_at' => $item['published_at'] ?? now(),
                    ]);

                    if ($post->wasRecentlyCreated) {
                        $newPosts++;
                        if ($shouldNotify) {
                            NotifyBlogPost::dispatch($post->id)->onConnection('database')->beforeCommit();
                        }
                    }
                }

                $current->update([
                    'title' => $current->title ?: $parsed['title'],
                    'baselined_at' => $current->baselined_at ?? now(),
                    'last_checked_at' => now(),
                    'last_error' => null,
                ]);

                return $newPosts;
            });
        } catch (Exception $e) {
            $blog->update([
                'last_checked_at' => now(),
                'last_error' => $e instanceof FeedException ? $e->getMessage() : __('The feed could not be checked.'),
            ]);

            throw $e;
        }
    }
}
