<?php

namespace App\Http\Middleware;

use App\Models\PersonalAccessToken;
use App\Models\User;
use App\Support\Database;
use App\Support\HttpException;
use App\Support\Request;
use App\Support\Response;
use Closure;

/** Bearer token guard (Sanctum's shape): sets the request's user or answers 401. */
final class Authenticate
{
    public function __construct(private Database $db)
    {
    }

    public function handle(Request $request, Closure $next): Response
    {
        $request->user = $this->user($request->bearerToken()) ?? throw new HttpException(401);

        return $next($request);
    }

    private function user(?string $token): ?array
    {
        // Check the shape before touching the database: <id>|<64 lowercase hex>.
        if ($token === null || !preg_match('/^([0-9]+)\|([0-9a-f]{64})$/D', $token, $m) || (string) (int) $m[1] !== (ltrim($m[1], '0') ?: '0')) {
            return null;
        }
        $row = PersonalAccessToken::find($this->db, (int) $m[1]);
        if ($row === null || !hash_equals($row['token'], hash('sha256', $m[2]))) {
            return null;
        }
        $user = User::find($this->db, (int) $row['user_id']);
        if ($user !== null) {
            PersonalAccessToken::touch($this->db, (int) $row['id']);
        }

        return $user;
    }
}
