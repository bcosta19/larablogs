<?php

namespace App\Services;

use Carbon\Carbon;
use DOMDocument;
use DOMElement;
use Exception;
use InvalidArgumentException;
use RuntimeException;

/**
 * @phpstan-type FeedItem array{guid: string, legacy_guid: ?string, title: string, url: string, published_at: ?Carbon}
 * @phpstan-type ParsedFeed array{title: string, website_url: string, items: list<FeedItem>}
 */
class FeedParser
{
    private const ATOM = 'http://www.w3.org/2005/Atom';

    private const XML = 'http://www.w3.org/XML/1998/namespace';

    /** @return ParsedFeed */
    public function parse(string $xml, string $feedUrl): array
    {
        $xml = trim($xml);
        $doc = new DOMDocument;
        if ($xml === '' || ! $doc->loadXML($xml, LIBXML_NONET | LIBXML_NOERROR | LIBXML_NOWARNING)) {
            throw new RuntimeException(__('Malformed feed XML.'));
        }
        $root = $doc->documentElement;
        $atom = $root?->localName === 'feed' && $root->namespaceURI === self::ATOM;
        $channel = $atom ? $root : ($root?->tagName === 'rss' ? $this->child($root, 'channel') : null);
        if ($channel === null) {
            throw new RuntimeException(__('The document is not an RSS or Atom feed.'));
        }

        [, $url] = $this->link($channel, $atom, $feedUrl);
        $items = [];
        foreach ($channel->childNodes as $item) {
            if (! $item instanceof DOMElement || $item->namespaceURI !== $channel->namespaceURI
                || $item->localName !== ($atom ? 'entry' : 'item')) {
                continue;
            }
            $title = $this->text($item, 'title');
            if ($title === '') {
                continue;
            }
            [$raw, $itemUrl] = $this->link($item, $atom, $feedUrl);
            $id = $this->text($item, $atom ? 'id' : 'guid');
            $date = $atom ? ($this->text($item, 'published') ?: $this->text($item, 'updated'))
                : ($this->text($item, 'pubDate') ?: trim($item->getElementsByTagNameNS('http://purl.org/dc/elements/1.1/', 'date')->item(0)->textContent ?? ''));
            $legacy = $id ?: ($raw ?: md5($title));
            $guid = $id ?: $raw;
            if ($guid === '') {
                $description = $atom ? ($this->text($item, 'summary') ?: $this->text($item, 'content')) : $this->text($item, 'description');
                $guid = 'sha256:'.hash('sha256', $title."\0".$date."\0".$description);
            } elseif (strlen($guid) > 250) {
                $guid = 'sha256:'.hash('sha256', $guid);
            }
            $items[] = [
                'guid' => $guid,
                'legacy_guid' => $guid === $legacy ? null : substr($legacy, 0, 250),
                'title' => $title,
                'url' => $itemUrl ?: ($this->webUrl($id, $item, $feedUrl, true) ?: ($url ?: $feedUrl)),
                'published_at' => $this->date($date),
            ];
        }

        return ['title' => $this->text($channel, 'title'), 'website_url' => $url, 'items' => $items];
    }

    private function child(DOMElement $element, string $name): ?DOMElement
    {
        foreach ($element->childNodes as $child) {
            if ($child instanceof DOMElement && $child->localName === $name && $child->namespaceURI === $element->namespaceURI) {
                return $child;
            }
        }

        return null;
    }

    private function text(DOMElement $element, string $name): string
    {
        return trim($this->child($element, $name)->textContent ?? '');
    }

    /** @return array{string, string} */
    private function link(DOMElement $element, bool $atom, string $feedUrl): array
    {
        foreach ($element->childNodes as $link) {
            if (! $link instanceof DOMElement || $link->localName !== 'link' || $link->namespaceURI !== $element->namespaceURI) {
                continue;
            }
            if ($atom && ! in_array($link->getAttribute('rel'), ['', 'alternate'], true)) {
                continue;
            }
            $raw = trim($atom ? $link->getAttribute('href') : $link->textContent);
            if ($raw !== '') {
                return [$raw, $this->webUrl($raw, $link, $feedUrl)];
            }
        }

        return ['', ''];
    }

    private function webUrl(string $reference, DOMElement $element, string $feedUrl, bool $absolute = false): string
    {
        if ($reference === '' || ($absolute && ! preg_match('~^https?://~i', $reference))) {
            return '';
        }
        $bases = [];
        for ($node = $element; $node instanceof DOMElement; $node = $node->parentNode) {
            if ($node->hasAttributeNS(self::XML, 'base')) {
                $bases[] = $node->getAttributeNS(self::XML, 'base');
            }
        }
        try {
            foreach (array_reverse($bases) as $base) {
                $feedUrl = PublicHttp::resolve($feedUrl, $base);
            }
            $url = PublicHttp::resolve($feedUrl, $reference);
        } catch (InvalidArgumentException) {
            return '';
        }

        return preg_match('~^https?://[^/]+~i', $url) ? $url : '';
    }

    private function date(string $value): ?Carbon
    {
        if ($value === '') {
            return null;
        }
        try {
            return Carbon::parse($value, 'UTC')->utc();
        } catch (Exception) {
            return null;
        }
    }
}
