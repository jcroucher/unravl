<?php

declare(strict_types=1);

namespace Tests;

final class BookmarkApiTest extends TestCase
{
    public function test_requests_without_a_token_are_rejected(): void
    {
        foreach ([['GET', '/api/bookmarks'], ['POST', '/api/bookmarks'], ['DELETE', '/api/bookmarks/1']] as [$method, $uri]) {
            $response = $this->call($method, $uri);
            $this->assertSame(401, $response->status, "{$method} {$uri}");
            $this->assertSame('Unauthenticated.', $response->data['message']);
        }
    }

    public function test_an_invalid_token_is_rejected(): void
    {
        $this->userWithToken();
        $this->assertSame(401, $this->call('GET', '/api/bookmarks', 'not-a-real-token')->status);
    }

    public function test_creating_a_bookmark_with_all_fields(): void
    {
        [, $token] = $this->userWithToken();

        $response = $this->call('POST', '/api/bookmarks', $token, [
            'url' => 'https://example.com/article',
            'title' => 'An article',
            'tags' => ['php', 'reading'],
        ]);

        $this->assertSame(201, $response->status);
        $bookmark = $response->data['data'];
        $this->assertIsInt($bookmark['id']);
        $this->assertSame('https://example.com/article', $bookmark['url']);
        $this->assertSame('An article', $bookmark['title']);
        $this->assertSame(['php', 'reading'], $bookmark['tags']);
        $this->assertMatchesRegularExpression('/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{6}Z$/', $bookmark['created_at']);
        $this->assertSame(['id', 'url', 'title', 'tags', 'created_at'], array_keys($bookmark));
    }

    public function test_title_and_tags_default_to_null_and_empty_list(): void
    {
        [, $token] = $this->userWithToken();

        $bookmark = $this->call('POST', '/api/bookmarks', $token, ['url' => 'https://example.com'])->data['data'];

        $this->assertNull($bookmark['title']);
        $this->assertSame([], $bookmark['tags']);

        $listed = $this->call('GET', '/api/bookmarks', $token)->data['data'][0];
        $this->assertNull($listed['title']);
        $this->assertSame([], $listed['tags']);
    }

    public function test_explicit_null_title_and_tags_are_accepted(): void
    {
        [, $token] = $this->userWithToken();

        $response = $this->call('POST', '/api/bookmarks', $token, ['url' => 'https://example.com', 'title' => null, 'tags' => null]);

        $this->assertSame(201, $response->status);
        $this->assertNull($response->data['data']['title']);
        $this->assertSame([], $response->data['data']['tags']);
    }

    public function test_tags_are_trimmed_and_deduplicated_in_order(): void
    {
        [, $token] = $this->userWithToken();

        $bookmark = $this->call('POST', '/api/bookmarks', $token, [
            'url' => 'https://example.com',
            'tags' => [' b ', 'a', 'b'],
        ])->data['data'];

        $this->assertSame(['b', 'a'], $bookmark['tags']);
    }

    public function test_url_is_required(): void
    {
        [, $token] = $this->userWithToken();

        foreach ([[], ['url' => ''], ['url' => '   '], ['url' => null], ['title' => 'no url']] as $body) {
            $response = $this->call('POST', '/api/bookmarks', $token, $body);
            $this->assertSame(422, $response->status, json_encode($body));
            $this->assertArrayHasKey('url', $response->data['errors']);
        }

        $this->assertSame(422, $this->call('POST', '/api/bookmarks', $token)->status, 'empty body');
    }

    /** @return iterable<string, array{0:array<string,mixed>,1:string}> */
    public static function invalidBookmarks(): iterable
    {
        yield 'url not a string' => [['url' => 123], 'url'];
        yield 'url not a url' => [['url' => 'not a url'], 'url'];
        yield 'url without scheme' => [['url' => 'example.com'], 'url'];
        yield 'non-http scheme' => [['url' => 'javascript:alert(1)'], 'url'];
        yield 'ftp scheme' => [['url' => 'ftp://example.com/file'], 'url'];
        yield 'url too long' => [['url' => 'https://example.com/' . str_repeat('a', 2048)], 'url'];
        yield 'title not a string' => [['url' => 'https://example.com', 'title' => ['x']], 'title'];
        yield 'title too long' => [['url' => 'https://example.com', 'title' => str_repeat('t', 256)], 'title'];
        yield 'tags not a list' => [['url' => 'https://example.com', 'tags' => 'php'], 'tags'];
        yield 'tags as object' => [['url' => 'https://example.com', 'tags' => ['a' => 'php']], 'tags'];
        yield 'tag not a string' => [['url' => 'https://example.com', 'tags' => ['ok', 5]], 'tags.1'];
        yield 'tag empty' => [['url' => 'https://example.com', 'tags' => ['  ']], 'tags.0'];
        yield 'tag too long' => [['url' => 'https://example.com', 'tags' => [str_repeat('x', 51)]], 'tags.0'];
        yield 'too many tags' => [['url' => 'https://example.com', 'tags' => array_map(fn ($i) => "t{$i}", range(1, 21))], 'tags'];
    }

    /** @param array<string,mixed> $body */
    #[\PHPUnit\Framework\Attributes\DataProvider('invalidBookmarks')]
    public function test_invalid_input_is_rejected_with_field_errors(array $body, string $field): void
    {
        [, $token] = $this->userWithToken();

        $response = $this->call('POST', '/api/bookmarks', $token, $body);

        $this->assertSame(422, $response->status);
        $this->assertIsString($response->data['message']);
        $this->assertArrayHasKey($field, $response->data['errors']);
        $this->assertSame([], $this->call('GET', '/api/bookmarks', $token)->data['data'], 'nothing was saved');
    }

    public function test_malformed_json_is_a_bad_request(): void
    {
        [, $token] = $this->userWithToken();

        $this->assertSame(400, $this->call('POST', '/api/bookmarks', $token, rawBody: '{"url":')->status);
        $this->assertSame(400, $this->call('POST', '/api/bookmarks', $token, rawBody: '["https://example.com"]')->status);
    }

    public function test_limits_are_inclusive(): void
    {
        [, $token] = $this->userWithToken();

        $response = $this->call('POST', '/api/bookmarks', $token, [
            'url' => 'https://example.com/' . str_repeat('a', 2048 - 20),
            'title' => str_repeat('t', 255),
            'tags' => array_map(fn ($i) => str_pad("t{$i}", 50, 'x'), range(1, 20)),
        ]);

        $this->assertSame(201, $response->status);
    }

    public function test_listing_is_newest_first(): void
    {
        [, $token] = $this->userWithToken();
        foreach (['https://one.example', 'https://two.example', 'https://three.example'] as $url) {
            $this->call('POST', '/api/bookmarks', $token, ['url' => $url]);
        }

        $response = $this->call('GET', '/api/bookmarks', $token);

        $this->assertSame(200, $response->status);
        $this->assertSame(
            ['https://three.example', 'https://two.example', 'https://one.example'],
            array_column($response->data['data'], 'url'),
        );
    }

    public function test_newest_first_uses_id_to_break_timestamp_ties(): void
    {
        [$userId, $token] = $this->userWithToken();
        $stmt = $this->pdo->prepare('INSERT INTO bookmarks (user_id, url, created_at) VALUES (?, ?, ?)');
        foreach (['https://first.example', 'https://second.example'] as $url) {
            $stmt->execute([$userId, $url, '2026-01-01T00:00:00.000000Z']);
        }

        $urls = array_column($this->call('GET', '/api/bookmarks', $token)->data['data'], 'url');

        $this->assertSame(['https://second.example', 'https://first.example'], $urls);
    }

    public function test_listing_can_be_filtered_by_tag(): void
    {
        [, $token] = $this->userWithToken();
        $this->call('POST', '/api/bookmarks', $token, ['url' => 'https://a.example', 'tags' => ['php', 'web']]);
        $this->call('POST', '/api/bookmarks', $token, ['url' => 'https://b.example', 'tags' => ['go']]);
        $this->call('POST', '/api/bookmarks', $token, ['url' => 'https://c.example', 'tags' => ['php']]);

        $php = $this->call('GET', '/api/bookmarks?tag=php', $token)->data['data'];
        $this->assertSame(['https://c.example', 'https://a.example'], array_column($php, 'url'));
        $this->assertSame(['php', 'web'], $php[1]['tags'], 'filtered results still carry all their tags');

        $this->assertSame([], $this->call('GET', '/api/bookmarks?tag=rust', $token)->data['data']);
        $this->assertCount(3, $this->call('GET', '/api/bookmarks?tag=', $token)->data['data'], 'empty filter is ignored');
        $this->assertSame([], $this->call('GET', '/api/bookmarks?tag=ph', $token)->data['data'], 'no partial matches');
    }

    public function test_tag_filter_must_be_a_single_value(): void
    {
        [, $token] = $this->userWithToken();

        $this->assertSame(422, $this->call('GET', '/api/bookmarks?tag[]=php', $token)->status);
    }

    public function test_deleting_a_bookmark(): void
    {
        [, $token] = $this->userWithToken();
        $id = $this->call('POST', '/api/bookmarks', $token, ['url' => 'https://example.com', 'tags' => ['x']])->data['data']['id'];

        $response = $this->call('DELETE', "/api/bookmarks/{$id}", $token);

        $this->assertSame(204, $response->status);
        $this->assertSame('', $response->body());
        $this->assertSame([], $this->call('GET', '/api/bookmarks', $token)->data['data']);
        $this->assertSame(0, (int) $this->pdo->query('SELECT COUNT(*) FROM bookmark_tags')->fetchColumn(), 'tags removed too');
        $this->assertSame(404, $this->call('DELETE', "/api/bookmarks/{$id}", $token)->status, 'second delete');
    }

    public function test_deleting_a_missing_or_malformed_id_is_not_found(): void
    {
        [, $token] = $this->userWithToken();

        foreach (['999', 'abc', '0', '-1', '1.5', '99999999999999999999999'] as $id) {
            $this->assertSame(404, $this->call('DELETE', "/api/bookmarks/{$id}", $token)->status, $id);
        }
    }

    public function test_users_only_see_their_own_bookmarks(): void
    {
        [, $alice] = $this->userWithToken('alice@example.com');
        [, $bob] = $this->userWithToken('bob@example.com');
        $this->call('POST', '/api/bookmarks', $alice, ['url' => 'https://alice.example', 'tags' => ['shared']]);
        $this->call('POST', '/api/bookmarks', $bob, ['url' => 'https://bob.example', 'tags' => ['shared']]);

        $this->assertSame(['https://alice.example'], array_column($this->call('GET', '/api/bookmarks', $alice)->data['data'], 'url'));
        $this->assertSame(['https://bob.example'], array_column($this->call('GET', '/api/bookmarks?tag=shared', $bob)->data['data'], 'url'));
    }

    public function test_users_cannot_delete_each_others_bookmarks(): void
    {
        [, $alice] = $this->userWithToken('alice@example.com');
        [, $bob] = $this->userWithToken('bob@example.com');
        $id = $this->call('POST', '/api/bookmarks', $alice, ['url' => 'https://alice.example'])->data['data']['id'];

        $response = $this->call('DELETE', "/api/bookmarks/{$id}", $bob);

        $this->assertSame(404, $response->status, 'looks the same as a missing bookmark');
        $this->assertCount(1, $this->call('GET', '/api/bookmarks', $alice)->data['data']);
    }

    public function test_every_token_of_a_user_works(): void
    {
        [$userId, $first] = $this->userWithToken();
        $second = (new \Bookmarks\Users($this->pdo))->createToken($userId);
        $this->call('POST', '/api/bookmarks', $first, ['url' => 'https://example.com']);

        $this->assertCount(1, $this->call('GET', '/api/bookmarks', $second)->data['data']);
    }

    public function test_tokens_are_stored_hashed(): void
    {
        [, $token] = $this->userWithToken();

        $stored = $this->pdo->query('SELECT token_hash FROM api_tokens')->fetchColumn();

        $this->assertNotSame($token, $stored);
        $this->assertSame(hash('sha256', $token), $stored);
    }

    public function test_unknown_routes_and_methods(): void
    {
        [, $token] = $this->userWithToken();

        $this->assertSame(404, $this->call('GET', '/api/nope', $token)->status);
        $this->assertSame(404, $this->call('GET', '/', $token)->status);

        $response = $this->call('PUT', '/api/bookmarks', $token);
        $this->assertSame(405, $response->status);
        $this->assertSame('GET, HEAD, POST', $response->headers['Allow']);
        $this->assertSame(405, $this->call('GET', '/api/bookmarks/1', $token)->status);
    }

    public function test_unicode_round_trips(): void
    {
        [, $token] = $this->userWithToken();

        $bookmark = $this->call('POST', '/api/bookmarks', $token, [
            'url' => 'https://例え.jp/パス',
            'title' => 'Café ☕',
            'tags' => ['日本語'],
        ])->data['data'];

        $this->assertSame('https://例え.jp/パス', $bookmark['url']);
        $this->assertSame('Café ☕', $bookmark['title']);
        $this->assertSame(['日本語'], $this->call('GET', '/api/bookmarks?tag=日本語', $token)->data['data'][0]['tags']);
    }
}
