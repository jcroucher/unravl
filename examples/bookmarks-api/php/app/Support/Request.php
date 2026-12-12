<?php

namespace App\Support;

use JsonException;
use stdClass;

final class Request
{
    /** Decoded, trailing-slash-free path; set by the kernel once it has been checked. */
    public string $path = '/';

    /** Route parameters, e.g. ['id' => 5]. */
    public array $params = [];

    /** The authenticated user's row, set by the auth middleware. */
    public ?array $user = null;

    private ?array $input = null;

    /** @param array<string, string> $headers names in any case */
    public function __construct(
        public readonly string $method,
        public readonly string $uri,
        array $headers = [],
        public readonly string $content = '',
    ) {
        $this->headers = array_change_key_case($headers, CASE_LOWER);
    }

    public readonly array $headers;

    public static function fromGlobals(): self
    {
        $headers = [];
        foreach ($_SERVER as $key => $value) {
            if (str_starts_with($key, 'HTTP_')) {
                $headers[str_replace('_', '-', substr($key, 5))] = (string) $value;
            } elseif ($key === 'CONTENT_TYPE' || $key === 'CONTENT_LENGTH') {
                $headers[str_replace('_', '-', $key)] = (string) $value;
            }
        }

        return new self($_SERVER['REQUEST_METHOD'] ?? 'GET', $_SERVER['REQUEST_URI'] ?? '/', $headers, (string) file_get_contents('php://input'));
    }

    public function header(string $name): ?string
    {
        return $this->headers[strtolower($name)] ?? null;
    }

    public function rawPath(): string
    {
        return explode('?', $this->uri, 2)[0];
    }

    public function rawQuery(): string
    {
        return explode('?', $this->uri, 2)[1] ?? '';
    }

    /** The path, percent-decoded, without trailing slashes. 400 when it is malformed. */
    public function decodedPath(): string
    {
        $path = self::decode($this->rawPath(), false);
        $trimmed = rtrim($path, '/');

        return $trimmed === '' ? '/' : $trimmed;
    }

    /** Laravel's expectsJson(): the most preferred Accept type is JSON, or an XHR that accepts anything. */
    public function expectsJson(): bool
    {
        $preferred = $this->preferredType();
        if ($preferred !== null && (str_contains($preferred, '/json') || str_contains($preferred, '+json'))) {
            return true;
        }

        return $this->header('X-Requested-With') === 'XMLHttpRequest' && ($preferred === null || $preferred === '*/*');
    }

    private function preferredType(): ?string
    {
        $accept = trim((string) $this->header('Accept'));
        if ($accept === '') {
            return null;
        }
        $best = null;
        $bestQ = -1.0;
        foreach (explode(',', $accept) as $range) {
            $parts = array_map('trim', explode(';', $range));
            $type = strtolower(array_shift($parts));
            if ($type === '') {
                continue;
            }
            $q = 1.0;
            foreach ($parts as $param) {
                [$name, $value] = array_map('trim', explode('=', $param, 2)) + [1 => ''];
                if (strtolower($name) === 'q') {
                    $q = is_numeric($value) ? (float) $value : 0.0;
                }
            }
            if ($q > $bestQ) {
                [$best, $bestQ] = [$type, $q];
            }
        }

        return $best;
    }

    /** The token from "Authorization: Bearer <token>", or null. */
    public function bearerToken(): ?string
    {
        if (!preg_match('/^([A-Za-z]+) +(.*)$/s', (string) $this->header('Authorization'), $m) || strcasecmp($m[1], 'Bearer') !== 0) {
            return null;
        }
        $token = trim($m[2]);

        return ($token === '' || strpbrk($token, " ,") !== false) ? null : $token;
    }

    /**
     * Read the query string and a JSON body, trimmed, with empty strings as null.
     * 400 for malformed input or a body that isn't valid JSON.
     */
    public function parseInput(): void
    {
        $query = [];
        foreach (explode('&', $this->rawQuery()) as $pair) {
            if ($pair === '') {
                continue;
            }
            [$key, $value] = explode('=', $pair, 2) + [1 => ''];
            $key = self::decode($key, true);
            $value = self::normalise(self::decode($value, true));
            if (str_ends_with($key, '[]')) {
                $name = substr($key, 0, -2);
                $query[$name] = is_array($query[$name] ?? null) ? $query[$name] : [];
                $query[$name][] = $value;
            } elseif ($value === null) {
                unset($query[$key]);
            } else {
                $query[$key] = $value;
            }
        }

        $body = [];
        if (str_contains(strtolower((string) $this->header('Content-Type')), 'json') && trim($this->content) !== '') {
            try {
                $decoded = json_decode($this->content, false, 512, JSON_THROW_ON_ERROR);
            } catch (JsonException) {
                throw new HttpException(400, 'The request body is not valid JSON.');
            }
            self::rejectNul($decoded);
            if ($decoded instanceof stdClass) {
                foreach (get_object_vars($decoded) as $key => $value) {
                    $body[(string) $key] = self::normalise($value);
                }
            }
        }

        $this->input = array_replace($query, $body);
    }

    /** Query parameters merged with the JSON body (the body wins), as Laravel's $request->all(). */
    public function input(): array
    {
        if ($this->input === null) {
            $this->parseInput();
        }

        return $this->input;
    }

    private static function decode(string $raw, bool $plusIsSpace): string
    {
        if (preg_match('/%(?![0-9A-Fa-f]{2})/', $raw)) {
            throw new HttpException(400);
        }
        $value = rawurldecode($plusIsSpace ? str_replace('+', ' ', $raw) : $raw);
        if (!mb_check_encoding($value, 'UTF-8') || str_contains($value, "\0")) {
            throw new HttpException(400);
        }

        return $value;
    }

    private static function rejectNul(mixed $value): void
    {
        if (is_string($value) && str_contains($value, "\0")) {
            throw new HttpException(400);
        }
        if (is_array($value) || $value instanceof stdClass) {
            foreach ((array) $value as $key => $item) {
                self::rejectNul((string) $key);
                self::rejectNul($item);
            }
        }
    }

    /** TrimStrings + ConvertEmptyStringsToNull, into lists and objects. */
    private static function normalise(mixed $value): mixed
    {
        if (is_string($value)) {
            $value = preg_replace('~^[\s\x{FEFF}\x{200B}\x{200E}]+|[\s\x{FEFF}\x{200B}\x{200E}]+$~u', '', $value);

            return $value === '' ? null : $value;
        }
        if (is_array($value)) {
            return array_map(self::normalise(...), $value);
        }
        if ($value instanceof stdClass) {
            $object = new stdClass();
            foreach (get_object_vars($value) as $key => $item) {
                $object->{$key} = self::normalise($item);
            }

            return $object;
        }

        return $value;
    }
}
