<?php

namespace App\Services;

use GuzzleHttp\Handler\CurlHandler;
use GuzzleHttp\Psr7\FnStream;
use GuzzleHttp\Psr7\Uri;
use GuzzleHttp\Psr7\UriResolver;
use GuzzleHttp\Psr7\Utils;
use Illuminate\Http\Client\Response;
use Illuminate\Support\Facades\Http;
use RuntimeException;

class PublicHttp
{
    public function __construct(private PublicArticleUrl $urls) {}

    /** @return array{url: string, response: Response} */
    public function get(string $url, string $accept, int $maxBytes, float $deadline): array
    {
        for ($redirect = 0; $redirect < 5; $redirect++) {
            if (self::now() >= $deadline) {
                throw new RuntimeException('Remote request timed out.');
            }
            $target = $this->urls->resolve($url);
            $uri = (new Uri($url))->withFragment('');
            $url = (string) ($uri->getPath() === '' ? $uri->withPath('/') : $uri);
            $timeout = $deadline - self::now();
            if ($timeout <= 0) {
                throw new RuntimeException('Remote request timed out.');
            }

            $curl = [];
            if (! filter_var($target['host'], FILTER_VALIDATE_IP)) {
                $addresses = array_map(fn (string $ip): string => str_contains($ip, ':') ? "[{$ip}]" : $ip, $target['addresses']);
                $curl[CURLOPT_RESOLVE] = ["{$target['host']}:{$target['port']}:".implode(',', $addresses)];
            }
            $sink = Utils::streamFor();
            $limitedSink = FnStream::decorate($sink, [
                'write' => static function (string $chunk) use ($sink, $maxBytes): int {
                    if (strlen($chunk) > $maxBytes - $sink->tell()) {
                        throw new RuntimeException('Remote response exceeds size limit.');
                    }

                    return $sink->write($chunk);
                },
            ]);

            // CURLOPT_RESOLVE pins the validated addresses; only the cURL handler honours it.
            $response = Http::setHandler(new CurlHandler)->accept($accept)->withUserAgent('Larablogs/1.0')
                ->connectTimeout(min(5, $timeout))->timeout($timeout)
                ->withOptions([
                    'allow_redirects' => false,
                    'proxy' => '',
                    'curl' => $curl,
                    'sink' => $limitedSink,
                ])->get($url);

            if (! $response->redirect()) {
                $size = $response->toPsrResponse()->getBody()->getSize();
                if ($size !== null && $size > $maxBytes) {
                    throw new RuntimeException('Remote response exceeds size limit.');
                }

                return ['url' => $url, 'response' => $response];
            }

            $location = $response->header('Location');
            if ($location === '') {
                throw new RuntimeException('Missing redirect target.');
            }
            $url = self::resolve($url, $location);
        }

        throw new RuntimeException('Too many redirects.');
    }

    public static function resolve(string $base, string $reference): string
    {
        return (string) UriResolver::resolve(new Uri($base), new Uri($reference))->withFragment('');
    }

    public static function now(): float
    {
        return hrtime(true) / 1e9;
    }
}
