<?php

namespace Tests\Feature;

use App\Models\Bookmark;
use App\Support\Log;
use Tests\TestCase;

final class BookmarkTest extends TestCase
{
    public function test_index_lists_own_bookmarks_newest_first(): void
    {
        $ann = $this->createUser();
        $bob = $this->createUser('bob@example.com', 'Bob');
        $this->app->db->query("INSERT INTO bookmarks (user_id, url, tags, created_at, updated_at) VALUES (?, 'https://old.example', '[]', '2026-01-01 00:00:00', '2026-01-01 00:00:00')", [$ann['id']]);
        Bookmark::create($this->app->db, (int) $ann['id'], ['url' => 'https://new.example', 'title' => null, 'tags' => []]);
        Bookmark::create($this->app->db, (int) $bob['id'], ['url' => 'https://bob.example', 'title' => null, 'tags' => []]);

        $response = $this->call('GET', '/api/bookmarks', headers: $this->actingAs($ann));

        $this->assertSame(200, $response->status);
        $this->assertSame('application/json', $response->header('Content-Type'));
        $this->assertSame(['https://new.example', 'https://old.example'], array_column($response->data()['data'], 'url'));
        $this->assertSame('2026-01-01T00:00:00.000000Z', $response->data()['data'][1]['created_at']);
        $this->assertSame(['id', 'url', 'title', 'tags', 'created_at'], array_keys($response->data()['data'][0]));
    }

    public function test_index_ties_on_created_at_are_newest_id_first(): void
    {
        $ann = $this->createUser();
        foreach (['https://a.example', 'https://b.example'] as $url) {
            $this->app->db->query("INSERT INTO bookmarks (user_id, url, tags, created_at, updated_at) VALUES (?, ?, '[]', '2026-01-01 00:00:00', '2026-01-01 00:00:00')", [$ann['id'], $url]);
        }

        $urls = array_column($this->call('GET', '/api/bookmarks', headers: $this->actingAs($ann))->data()['data'], 'url');

        $this->assertSame(['https://b.example', 'https://a.example'], $urls);
    }

    public function test_index_is_empty_list_wrapped_in_data(): void
    {
        $response = $this->call('GET', '/api/bookmarks', headers: $this->actingAs($this->createUser()));

        $this->assertSame('{"data":[]}', $response->body);
    }

    public function test_index_filters_by_tag(): void
    {
        $ann = $this->createUser();
        $auth = $this->actingAs($ann);
        $this->call('POST', '/api/bookmarks', ['url' => 'https://a.example', 'tags' => ['php', 'web']], $auth);
        $this->call('POST', '/api/bookmarks', ['url' => 'https://b.example', 'tags' => ['go']], $auth);
        $this->call('POST', '/api/bookmarks', ['url' => 'https://c.example', 'tags' => ['café']], $auth);

        $this->assertSame(['https://a.example'], array_column($this->call('GET', '/api/bookmarks?tag=php', headers: $auth)->data()['data'], 'url'));
        $this->assertSame(['https://c.example'], array_column($this->call('GET', '/api/bookmarks?tag=caf%C3%A9', headers: $auth)->data()['data'], 'url'));
        $this->assertSame([], $this->call('GET', '/api/bookmarks?tag=PHP', headers: $auth)->data()['data']);
        $this->assertCount(3, $this->call('GET', '/api/bookmarks?tag=', headers: $auth)->data()['data']);
        $this->assertSame(['https://a.example'], array_column($this->call('GET', '/api/bookmarks?tag=+php+', headers: $auth)->data()['data'], 'url'));
    }

    public function test_tag_filter_is_validated(): void
    {
        $auth = $this->actingAs($this->createUser());

        $list = $this->call('GET', '/api/bookmarks?tag[]=php', headers: $auth);
        $long = $this->call('GET', '/api/bookmarks?tag=' . str_repeat('a', 51), headers: $auth);

        $this->assertSame(422, $list->status);
        $this->assertSame(['message' => 'The tag field must be a string.', 'errors' => ['tag' => ['The tag field must be a string.']]], $list->data());
        $this->assertSame(422, $long->status);
        $this->assertSame('The tag field must not be greater than 50 characters.', $long->data()['message']);
    }

    public function test_store_creates_with_defaults(): void
    {
        $ann = $this->createUser();

        $response = $this->call('POST', '/api/bookmarks', ['url' => '  https://example.com/a?b=c  '], $this->actingAs($ann));

        $this->assertSame(201, $response->status);
        $data = $response->data()['data'];
        $this->assertSame('https://example.com/a?b=c', $data['url']);
        $this->assertNull($data['title']);
        $this->assertSame([], $data['tags']);
        $this->assertMatchesRegularExpression('/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.000000Z$/', $data['created_at']);
        $this->assertStringContainsString('"tags":[]', $response->body);
        $this->assertSame((int) $ann['id'], (int) $this->app->db->query('SELECT user_id FROM bookmarks WHERE id = ?', [$data['id']])->fetchColumn());
    }

    public function test_store_with_title_and_tags(): void
    {
        $response = $this->call('POST', '/api/bookmarks', ['url' => 'https://例え.jp/ü', 'title' => ' Ünïcode & <b> ', 'tags' => ['a', ' b ']], $this->actingAs($this->createUser()));

        $this->assertSame(201, $response->status);
        $this->assertSame(['id', 'url', 'title', 'tags', 'created_at'], array_keys($response->data()['data']));
        $this->assertSame('Ünïcode & <b>', $response->data()['data']['title']);
        $this->assertSame(['a', 'b'], $response->data()['data']['tags']);
        $this->assertStringContainsString('"url":"https://例え.jp/ü"', $response->body);
    }

    public function test_store_treats_empty_title_and_empty_tags_as_absent(): void
    {
        $response = $this->call('POST', '/api/bookmarks', ['url' => 'https://example.com', 'title' => '   ', 'tags' => []], $this->actingAs($this->createUser()));

        $this->assertSame(201, $response->status);
        $this->assertNull($response->data()['data']['title']);
        $this->assertSame([], $response->data()['data']['tags']);
    }

    public function test_store_requires_url(): void
    {
        $response = $this->call('POST', '/api/bookmarks', ['title' => 'x'], $this->actingAs($this->createUser()));

        $this->assertSame(422, $response->status);
        $this->assertSame(['message' => 'The url field is required.', 'errors' => ['url' => ['The url field is required.']]], $response->data());
    }

    public function test_store_reports_every_error_in_rule_order(): void
    {
        $response = $this->call('POST', '/api/bookmarks', [
            'url' => 'ftp://' . str_repeat('a', 2048),
            'title' => str_repeat('t', 256),
            'tags' => ['ok', '', 5, str_repeat('x', 51)],
        ], $this->actingAs($this->createUser()));

        $this->assertSame(422, $response->status);
        $this->assertSame([
            'message' => 'The url field must be a valid URL. (and 5 more errors)',
            'errors' => [
                'url' => ['The url field must be a valid URL.', 'The url field must not be greater than 2048 characters.'],
                'title' => ['The title field must not be greater than 255 characters.'],
                'tags.1' => ['The tags.1 field is required.'],
                'tags.2' => ['The tags.2 field must be a string.'],
                'tags.3' => ['The tags.3 field must not be greater than 50 characters.'],
            ],
        ], $response->data());
    }

    public function test_store_wrong_shapes(): void
    {
        $auth = $this->actingAs($this->createUser());

        $object = $this->call('POST', '/api/bookmarks', ['url' => 'https://example.com', 'tags' => (object) ['0' => 'a']], $auth);
        $string = $this->call('POST', '/api/bookmarks', ['url' => 'https://example.com', 'tags' => 'a'], $auth);
        $number = $this->call('POST', '/api/bookmarks', ['url' => 123, 'title' => ['x']], $auth);
        $empty = $this->call('POST', '/api/bookmarks', ['url' => 'https://example.com', 'tags' => (object) []], $auth);

        $this->assertSame(['tags' => ['The tags field must be an array.']], $object->data()['errors']);
        $this->assertSame(['tags' => ['The tags field must be an array.']], $string->data()['errors']);
        $this->assertSame(['url' => ['The url field must be a string.'], 'title' => ['The title field must be a string.']], $number->data()['errors']);
        $this->assertSame('The url field must be a string. (and 1 more error)', $number->data()['message']);
        $this->assertSame(['tags' => ['The tags field must be an array.']], $empty->data()['errors']);
    }

    public function test_store_rejects_invalid_urls(): void
    {
        $auth = $this->actingAs($this->createUser());
        foreach (['https://example.com/a b', 'https://', 'http:///x', 'example.com', 'javascript:alert(1)', 'https://exa mple.com', "https://example.com/\u{7}"] as $url) {
            $this->assertSame(422, $this->call('POST', '/api/bookmarks', ['url' => $url], $auth)->status, $url);
        }
    }

    public function test_store_ignores_non_json_bodies(): void
    {
        $response = $this->call('POST', '/api/bookmarks', headers: $this->actingAs($this->createUser()) + ['Content-Type' => 'application/x-www-form-urlencoded'], raw: 'url=https%3A%2F%2Fexample.com');

        $this->assertSame(422, $response->status);
        $this->assertSame('The url field is required.', $response->data()['message']);
    }

    public function test_destroy_deletes_own_bookmark(): void
    {
        $ann = $this->createUser();
        $auth = $this->actingAs($ann);
        $id = $this->call('POST', '/api/bookmarks', ['url' => 'https://example.com'], $auth)->data()['data']['id'];

        $response = $this->call('DELETE', "/api/bookmarks/$id", headers: $auth);

        $this->assertSame(204, $response->status);
        $this->assertSame('', $response->body);
        $this->assertNull(Bookmark::find($this->app->db, $id));
        $this->assertSame(404, $this->call('DELETE', "/api/bookmarks/$id", headers: $auth)->status);
    }

    public function test_users_cannot_see_or_delete_each_others_bookmarks(): void
    {
        $ann = $this->createUser();
        $bob = $this->createUser('bob@example.com', 'Bob');
        $id = $this->call('POST', '/api/bookmarks', ['url' => 'https://ann.example', 'tags' => ['x']], $this->actingAs($ann))->data()['data']['id'];
        $bobAuth = $this->actingAs($bob);

        $this->assertSame([], $this->call('GET', '/api/bookmarks', headers: $bobAuth)->data()['data']);
        $this->assertSame([], $this->call('GET', '/api/bookmarks?tag=x', headers: $bobAuth)->data()['data']);
        $delete = $this->call('DELETE', "/api/bookmarks/$id", headers: $bobAuth);
        $this->assertSame(404, $delete->status);
        $this->assertSame(['message' => 'Not Found'], $delete->data());
        $this->assertNotNull(Bookmark::find($this->app->db, $id));
    }

    public function test_destroy_with_leading_zeros_and_missing_ids(): void
    {
        $auth = $this->actingAs($this->createUser());
        $id = $this->call('POST', '/api/bookmarks', ['url' => 'https://example.com'], $auth)->data()['data']['id'];

        $this->assertSame(404, $this->call('DELETE', '/api/bookmarks/9223372036854775807', headers: $auth)->status);
        $this->assertSame(204, $this->call('DELETE', "/api/bookmarks/00$id", headers: $auth)->status);
    }

    public function test_a_row_with_bad_tags_is_a_logged_500_without_details(): void
    {
        Log::$stream = $log = tempnam(sys_get_temp_dir(), "log");
        $ann = $this->createUser();
        $this->app->db->query("INSERT INTO bookmarks (user_id, url, tags, created_at, updated_at) VALUES (?, 'https://x.example', '[\"a\", 1]', '2026-01-01 00:00:00', '2026-01-01 00:00:00')", [$ann['id']]);

        $json = $this->call('GET', '/api/bookmarks', headers: $this->actingAs($ann));

        $this->assertSame(500, $json->status);
        $this->assertSame(['message' => 'Server Error'], $json->data());
        $this->assertStringContainsString("Bookmark", file_get_contents($log));
        unlink($log);
    }
}
