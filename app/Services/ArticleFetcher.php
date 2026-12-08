<?php

namespace App\Services;

use RuntimeException;

class ArticleFetcher
{
    private const MAX_BYTES = 2 * 1024 * 1024;

    public function __construct(private PublicHttp $http) {}

    public function fetch(string $url): string
    {
        $response = $this->http->get($url, 'text/html,application/xhtml+xml', self::MAX_BYTES, PublicHttp::now() + 15)['response'];
        $type = strtolower($response->header('Content-Type'));
        if (! $response->successful() || ! (str_contains($type, 'text/html') || str_contains($type, 'application/xhtml+xml'))) {
            throw new RuntimeException('Article content is unavailable.');
        }

        return $response->body();
    }
}
