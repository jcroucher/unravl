<?php

namespace App\Support;

final class Response
{
    private const REASONS = [200 => "OK", 201 => "Created", 204 => "No Content", 400 => "Bad Request", 401 => "Unauthorized", 404 => "Not Found", 405 => "Method Not Allowed", 413 => "Content Too Large", 422 => "Unprocessable Content", 500 => "Internal Server Error"];

    public function __construct(public int $status = 200, public array $headers = [], public string $body = '')
    {
    }

    public static function json(int $status, mixed $data, array $headers = []): self
    {
        $body = json_encode($data, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR);

        return new self($status, ['Content-Type' => 'application/json'] + $headers, $body);
    }

    public static function noContent(): self
    {
        return new self(204);
    }

    public function header(string $name): ?string
    {
        foreach ($this->headers as $key => $value) {
            if (strcasecmp($key, $name) === 0) {
                return $value;
            }
        }

        return null;
    }

    /** Decoded JSON body (tests). */
    public function data(): mixed
    {
        return json_decode($this->body, true);
    }

    public function send(): void
    {
        header(sprintf("HTTP/1.1 %d %s", $this->status, self::REASONS[$this->status] ?? ""), true, $this->status);
        header_remove('X-Powered-By');
        foreach ($this->headers as $name => $value) {
            header("$name: $value");
        }
        echo $this->body;
    }
}
