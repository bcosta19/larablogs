<?php

use App\Services\FeedParser;
use Tests\TestCase;

uses(TestCase::class);

test('parses standard RSS 2.0 feed xml correctly', function () {
    $parser = new FeedParser;

    $xml = <<<'XML'
    <?xml version="1.0" encoding="UTF-8"?>
    <rss version="2.0">
      <channel>
        <title>Laravel News</title>
        <link>https://laravel-news.com</link>
        <item>
          <title>Laravel 13 Released</title>
          <link>https://laravel-news.com/laravel-13</link>
          <guid>ln-13001</guid>
          <pubDate>Mon, 26 Oct 2026 10:00:00 +0000</pubDate>
        </item>
      </channel>
    </rss>
    XML;

    $result = $parser->parse($xml, 'https://laravel-news.com/feed');

    expect($result['title'])->toBe('Laravel News')
        ->and($result['website_url'])->toBe('https://laravel-news.com')
        ->and($result['items'])->toHaveCount(1)
        ->and($result['items'][0]['title'])->toBe('Laravel 13 Released')
        ->and($result['items'][0]['guid'])->toBe('ln-13001')
        ->and($result['items'][0]['url'])->toBe('https://laravel-news.com/laravel-13');
});

test('parses standard Atom feed xml correctly', function () {
    $parser = new FeedParser;

    $xml = <<<'XML'
    <?xml version="1.0" encoding="utf-8"?>
    <feed xmlns="http://www.w3.org/2005/Atom">
      <title>Overreacted</title>
      <link rel="alternate" href="https://overreacted.io"/>
      <entry>
        <title>A Chain Reaction</title>
        <link rel="alternate" href="https://overreacted.io/a-chain-reaction/"/>
        <id>https://overreacted.io/a-chain-reaction/</id>
        <updated>2026-10-20T00:00:00Z</updated>
      </entry>
    </feed>
    XML;

    $result = $parser->parse($xml, 'https://overreacted.io/feed');

    expect($result['title'])->toBe('Overreacted')
        ->and($result['website_url'])->toBe('https://overreacted.io')
        ->and($result['items'])->toHaveCount(1)
        ->and($result['items'][0]['title'])->toBe('A Chain Reaction')
        ->and($result['items'][0]['guid'])->toBe('https://overreacted.io/a-chain-reaction/');
});

test('rejects malformed XML and non-feed XML but accepts empty RSS', function () {
    $parser = new FeedParser;
    $url = 'https://example.com/feed.xml';
    expect(fn () => $parser->parse('<malformed><unclosed>', $url))->toThrow(RuntimeException::class, 'Malformed feed XML.');
    expect(fn () => $parser->parse('<catalog/>', $url))->toThrow(RuntimeException::class, 'The document is not an RSS or Atom feed.');
    expect($parser->parse('<rss><channel/></rss>', $url)['items'])->toBe([]);
});

test('resolves prefixed Atom links and UTC dates and distinguishes long IDs', function () {
    $prefix = str_repeat('x', 250);
    $xml = <<<XML
        <a:feed xmlns:a="http://www.w3.org/2005/Atom" xml:base="/posts/">
          <a:entry xml:base="news/">
            <a:title>First</a:title>
            <a:id>{$prefix}a</a:id>
            <a:link href="first"/>
            <a:updated>2026-10-20T09:00:00-03:00</a:updated>
          </a:entry>
          <a:entry>
            <a:title>Second</a:title>
            <a:id>{$prefix}b</a:id>
            <a:link href="second"/>
          </a:entry>
        </a:feed>
        XML;

    [$first, $second] = (new FeedParser)->parse($xml, 'https://example.com/blog/feed')['items'];
    expect($first['url'])->toBe('https://example.com/posts/news/first')
        ->and($second['url'])->toBe('https://example.com/posts/second')
        ->and($first['published_at']->toIso8601String())->toBe('2026-10-20T12:00:00+00:00')
        ->and($first['guid'])->not->toBe($second['guid'])
        ->and($first['legacy_guid'])->toBe($prefix);
});
