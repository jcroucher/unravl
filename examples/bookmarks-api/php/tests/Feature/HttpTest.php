<?php

namespace Tests\Feature;

use Tests\TestCase;

final class HttpTest extends TestCase
{
    public function test_up_is_200_without_auth_or_input(): void
    {
        $response = $this->call('GET', '/up?x=%ZZ&y=%00', headers: ['Accept' => 'text/html']);

        $this->assertSame(200, $response->status);
        $this->assertSame('{"status":"up"}', $response->body);
        $this->assertSame('nosniff', $response->header('X-Content-Type-Options'));
        $this->assertSame('SAMEORIGIN', $response->header('X-Frame-Options'));
    }

    public function test_unknown_path_is_404_json_under_api_and_html_elsewhere(): void
    {
        $api = $this->call('GET', '/api/nope', headers: ['Accept' => 'text/html']);
        $html = $this->call('GET', '/nope', headers: ['Accept' => 'text/html']);
        $json = $this->call('GET', '/nope');

        $this->assertSame([404, ['message' => 'Not Found']], [$api->status, $api->data()]);
        $this->assertSame(404, $html->status);
        $this->assertSame('text/html; charset=UTF-8', $html->header('Content-Type'));
        $this->assertStringContainsString('404 Not Found', $html->body);
        $this->assertSame('{"message":"Not Found"}', $json->body);
        $this->assertSame('nosniff', $html->header('X-Content-Type-Options'));
    }

    public function test_expects_json_follows_the_most_preferred_accept_type(): void
    {
        $cases = [
            'text/html, application/json' => 'html',
            'application/json;q=0.5, text/html;q=0.4' => 'json',
            'text/html;q=0.1, application/vnd.api+json' => 'json',
            'text/html;q=x, application/json;q=0.1' => 'json',
            '*/*' => 'html',
        ];
        foreach ($cases as $accept => $expected) {
            $type = $this->call('GET', '/nope', headers: ['Accept' => $accept])->header('Content-Type');
            $this->assertSame($expected === 'json' ? 'application/json' : 'text/html; charset=UTF-8', $type, $accept);
        }
        $xhr = $this->app->handle(new \App\Support\Request('GET', '/nope', ['X-Requested-With' => 'XMLHttpRequest']));
        $this->assertSame('application/json', $xhr->header('Content-Type'));
        $plain = $this->app->handle(new \App\Support\Request('GET', '/nope'));
        $this->assertSame('text/html; charset=UTF-8', $plain->header('Content-Type'));
    }

    public function test_wrong_verb_is_405_with_allow_even_without_credentials(): void
    {
        $put = $this->call('PUT', '/api/bookmarks');
        $get = $this->call('GET', '/api/bookmarks/1');
        $post = $this->call('POST', '/up');

        $this->assertSame([405, 'GET, HEAD, POST', ['message' => 'Method Not Allowed']], [$put->status, $put->header('Allow'), $put->data()]);
        $this->assertSame([405, 'DELETE'], [$get->status, $get->header('Allow')]);
        $this->assertSame([405, 'GET, HEAD'], [$post->status, $post->header('Allow')]);
    }

    public function test_options_on_known_path_is_200_with_allow_and_no_auth(): void
    {
        $response = $this->call('OPTIONS', '/api/bookmarks');

        $this->assertSame([200, 'GET, HEAD, POST', ''], [$response->status, $response->header('Allow'), $response->body]);
        $this->assertSame('DELETE', $this->call('OPTIONS', '/api/bookmarks/5')->header('Allow'));
        $this->assertSame(404, $this->call('OPTIONS', '/api/nope')->status);
    }

    public function test_head_answers_like_get_without_a_body(): void
    {
        $auth = $this->actingAs($this->createUser());

        $ok = $this->call('HEAD', '/api/bookmarks', headers: $auth);
        $unauthenticated = $this->call('HEAD', '/api/bookmarks');
        $up = $this->call('HEAD', '/up');

        $this->assertSame([200, ''], [$ok->status, $ok->body]);
        $this->assertSame('application/json', $ok->header('Content-Type'));
        $this->assertSame([401, ''], [$unauthenticated->status, $unauthenticated->body]);
        $this->assertSame([200, ''], [$up->status, $up->body]);
    }

    public function test_bad_ids_are_404_before_auth(): void
    {
        foreach (['abc', '+5', '-1', '%205', '5.0', '0x5', '99999999999999999999', '9223372036854775808'] as $id) {
            $response = $this->call('DELETE', "/api/bookmarks/$id");
            $this->assertSame(404, $response->status, $id);
        }
    }

    public function test_paths_are_matched_as_sent(): void
    {
        $auth = $this->actingAs($this->createUser());

        $this->assertSame(200, $this->call('GET', '/api/bookmarks/', headers: $auth)->status);
        $this->assertSame(200, $this->call('GET', '/api/bookmarks///', headers: $auth)->status);
        $this->assertSame(404, $this->call('GET', '//api/bookmarks', headers: $auth)->status);
        $this->assertSame(404, $this->call('GET', '/API/bookmarks', headers: $auth)->status);
        $this->assertSame(200, $this->call('GET', '/up/')->status);
    }

    public function test_body_that_is_not_valid_json_is_400_after_auth(): void
    {
        $auth = $this->actingAs($this->createUser());
        foreach (['{"url":', "{\"url\": \"\xff\"}", "{\"url\": \"a\tb\"}", '{"url": "\ud800"}'] as $raw) {
            $response = $this->call('POST', '/api/bookmarks', headers: $auth, raw: $raw);
            $this->assertSame([400, ['message' => 'The request body is not valid JSON.']], [$response->status, $response->data()], $raw);
        }
        $this->assertSame(401, $this->call('POST', '/api/bookmarks', raw: '{nope')->status);
    }

    public function test_valid_json_that_is_not_an_object_or_is_blank_is_empty_input(): void
    {
        $auth = $this->actingAs($this->createUser());
        foreach (['[1,2]', '"https://example.com"', '', "  \n "] as $raw) {
            $this->assertSame(422, $this->call('POST', '/api/bookmarks', headers: $auth, raw: $raw)->status, var_export($raw, true));
        }
    }

    public function test_malformed_input_is_400(): void
    {
        $auth = $this->actingAs($this->createUser());

        $this->assertSame(['message' => 'Bad Request'], $this->call('GET', '/api/bookmarks?tag=%ZZ', headers: $auth)->data());
        $this->assertSame(400, $this->call('GET', '/api/bookmarks?tag=%00', headers: $auth)->status);
        $this->assertSame(400, $this->call('GET', '/api/bookmarks?tag=%C3', headers: $auth)->status);
        $this->assertSame(400, $this->call('GET', '/api/bookmarks%ZZ', headers: $auth)->status);
        $this->assertSame(400, $this->call('DELETE', '/api/bookmarks/1?x=%ZZ', headers: $auth)->status);
        $this->assertSame(400, $this->call('POST', '/api/bookmarks', ['url' => "https://example.com/\u{0}"], $auth)->status);
        $this->assertSame(400, $this->call('POST', '/api/bookmarks', ['url' => 'https://example.com', 'tags' => ["a\u{0}"]], $auth)->status);
        $this->assertSame(401, $this->call('GET', '/api/bookmarks?tag=%ZZ')->status);
    }

    public function test_query_strings_use_only_ampersand_and_keep_the_last_value(): void
    {
        $auth = $this->actingAs($this->createUser());
        $this->call('POST', '/api/bookmarks', ['url' => 'https://a.example', 'tags' => ['b;c', 'z']], $auth);

        $this->assertCount(1, $this->call('GET', '/api/bookmarks?tag=b;c', headers: $auth)->data()['data']);
        $this->assertCount(1, $this->call('GET', '/api/bookmarks?tag=nope&tag=z', headers: $auth)->data()['data']);
    }

    public function test_body_over_2_mib_is_413_before_auth(): void
    {
        $big = '{"url":"' . str_repeat('a', 2_097_152) . '"}';

        $response = $this->call('POST', '/api/bookmarks', raw: $big);
        $declared = $this->call('POST', '/api/bookmarks', headers: ['Content-Length' => '99999999999'], raw: '{}');

        $this->assertSame([413, ['message' => 'The POST data is too large.']], [$response->status, $response->data()]);
        $this->assertSame(413, $declared->status);
        $this->assertSame(404, $this->call('POST', '/api/nope', raw: $big)->status);
    }

    public function test_json_output_writes_slashes_and_unicode_as_themselves(): void
    {
        $response = $this->call('POST', '/api/bookmarks', ['url' => 'https://example.com/<a>&b', 'title' => 'é/ü'], $this->actingAs($this->createUser()));

        $this->assertStringContainsString('"url":"https://example.com/<a>&b","title":"é/ü"', $response->body);
    }
}
