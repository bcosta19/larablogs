<?php

// Parity helper for the Go port (gblog/internal/feed): runs the Laravel FeedParser over every
// *.xml file in the given directories and writes <name>.json next to each file. The feed URL
// comes from <name>.url when present, otherwise a fixed example URL.
//   php parity/feed-golden.php gblog/internal/feed/testdata/golden [more dirs...]

use App\Services\FeedException;
use App\Services\FeedParser;
use Illuminate\Contracts\Console\Kernel;

require __DIR__.'/../vendor/autoload.php';
$app = require __DIR__.'/../bootstrap/app.php';
$app->make(Kernel::class)->bootstrap();
app()->setLocale('en');

$parser = app(FeedParser::class);
foreach (array_slice($argv, 1) as $dir) {
    foreach (glob(rtrim($dir, '/').'/*.xml') as $file) {
        $base = substr($file, 0, -4);
        $feedUrl = is_file("$base.url") ? trim(file_get_contents("$base.url")) : 'https://blog.example.com/feeds/main.xml';
        try {
            $feed = $parser->parse(file_get_contents($file), $feedUrl);
            $result = [
                'feed_url' => $feedUrl,
                'error' => null,
                'title' => $feed['title'],
                'website_url' => $feed['website_url'],
                'items' => array_map(fn (array $item): array => [
                    'guid' => $item['guid'],
                    'legacy_guid' => $item['legacy_guid'],
                    'title' => $item['title'],
                    'url' => $item['url'],
                    'published_at' => $item['published_at']?->format('Y-m-d\TH:i:s\Z'),
                ], $feed['items']),
            ];
        } catch (FeedException $e) {
            $result = ['feed_url' => $feedUrl, 'error' => $e->getMessage(), 'title' => '', 'website_url' => '', 'items' => []];
        }
        file_put_contents("$base.json", json_encode($result, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE).PHP_EOL);
        echo basename($file), ': ', $result['error'] ?? count($result['items']).' items', PHP_EOL;
    }
}
