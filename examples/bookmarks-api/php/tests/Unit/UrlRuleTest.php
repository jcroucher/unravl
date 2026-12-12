<?php

namespace Tests\Unit;

use App\Support\Validator;
use PHPUnit\Framework\TestCase;

final class UrlRuleTest extends TestCase
{
    public function test_valid_urls(): void
    {
        foreach ([
            'http://example.com', 'HTTPS://Example.com/a?b=c#d', 'https://例え.jp', 'https://example.com:99999',
            'https://user:pass@example.com/', 'http://127.0.0.1:8080/x', 'http://[::1]/', 'https://localhost',
            'https://a-b.example.co.uk/path/with%20escape',
        ] as $url) {
            $this->assertTrue(Validator::isUrl($url), $url);
        }
    }

    public function test_invalid_urls(): void
    {
        foreach ([
            'https://example.com/a b', 'https://', 'http:///x', 'ftp://example.com', 'example.com', 'mailto:a@b.c',
            'https://exa_mple.com', 'http://[nope]/', "https://example.com/\n", 'https://example.com:', ' https://example.com',
            "https://example.com\u{2003}/",
        ] as $url) {
            $this->assertFalse(Validator::isUrl($url), $url);
        }
    }
}
