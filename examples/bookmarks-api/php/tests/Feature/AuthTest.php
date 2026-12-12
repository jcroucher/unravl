<?php

namespace Tests\Feature;

use App\Models\PersonalAccessToken;
use Tests\TestCase;

final class AuthTest extends TestCase
{
    private function authStatus(?string $authorization): int
    {
        return $this->call('GET', '/api/bookmarks', headers: $authorization === null ? [] : ['Authorization' => $authorization])->status;
    }

    public function test_every_route_needs_a_token(): void
    {
        foreach ([['GET', '/api/bookmarks'], ['POST', '/api/bookmarks'], ['DELETE', '/api/bookmarks/1']] as [$method, $uri]) {
            $response = $this->call($method, $uri);
            $this->assertSame([401, ['message' => 'Unauthenticated.']], [$response->status, $response->data()], "$method $uri");
        }
    }

    public function test_bad_tokens_are_401(): void
    {
        $token = PersonalAccessToken::create($this->app->db, (int) $this->createUser()['id']);
        [$id, $secret] = explode('|', $token);

        $this->assertSame(401, $this->authStatus(null));
        $this->assertSame(401, $this->authStatus("Basic $token"));
        $this->assertSame(401, $this->authStatus("Basic x, Bearer $token"));
        $this->assertSame(401, $this->authStatus('Bearer'));
        $this->assertSame(401, $this->authStatus("Bearer $secret"));
        $this->assertSame(401, $this->authStatus("Bearer abc|$secret"));
        $this->assertSame(401, $this->authStatus('Bearer 999|' . $secret));
        $this->assertSame(401, $this->authStatus("Bearer $id|" . str_repeat('0', 64)));
        $this->assertSame(401, $this->authStatus("Bearer $id|" . substr($secret, 0, 63)));
        $this->assertSame(401, $this->authStatus("Bearer $id|" . strtoupper($secret)));
        $this->assertSame(401, $this->authStatus("Bearer $token,x"));
        $this->assertSame(401, $this->authStatus("Bearer $id |$secret"));
        $this->assertSame(401, $this->authStatus("Bearer 99999999999999999999|$secret"));
    }

    public function test_valid_tokens_in_any_case_and_spacing(): void
    {
        $token = PersonalAccessToken::create($this->app->db, (int) $this->createUser()['id']);
        [$id, $secret] = explode('|', $token);

        $this->assertSame(200, $this->authStatus("Bearer $token"));
        $this->assertSame(200, $this->authStatus("bearer $token"));
        $this->assertSame(200, $this->authStatus("BEARER  $token "));
        $this->assertSame(200, $this->authStatus("Bearer 00$id|$secret"));
    }

    public function test_only_the_hash_is_stored_and_last_used_at_is_set(): void
    {
        $token = PersonalAccessToken::create($this->app->db, (int) $this->createUser()['id']);
        [$id, $secret] = explode('|', $token);
        $this->assertMatchesRegularExpression('/^[0-9]+\|[0-9a-f]{64}$/', $token);

        $this->authStatus("Bearer $token");

        $row = PersonalAccessToken::find($this->app->db, (int) $id);
        $this->assertSame(hash('sha256', $secret), $row['token']);
        $this->assertNotSame($secret, $row['token']);
        $this->assertNotNull($row['last_used_at']);
        $this->assertSame('cli', $row['name']);
    }

    public function test_a_deleted_users_token_is_401(): void
    {
        $user = $this->createUser();
        $headers = $this->actingAs($user);
        $this->app->db->query('DELETE FROM users WHERE id = ?', [$user['id']]);

        $this->assertSame(401, $this->call('GET', '/api/bookmarks', headers: $headers)->status);
    }
}
