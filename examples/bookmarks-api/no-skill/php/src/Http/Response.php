<?php

declare(strict_types=1);

namespace Bookmarks\Http;

final class Response
{
    /** @param array<string,string> $headers */
    public function __construct(
        public readonly int $status,
        public readonly mixed $data = null,
        public readonly array $headers = [],
    ) {
    }

    public static function json(mixed $data, int $status = 200, array $headers = []): self
    {
        return new self($status, $data, $headers);
    }

    public static function noContent(): self
    {
        return new self(204);
    }

    public function body(): string
    {
        if ($this->status === 204) {
            return '';
        }

        return json_encode($this->data, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR);
    }

    public function send(): void
    {
        http_response_code($this->status);
        if ($this->status !== 204) {
            header('Content-Type: application/json');
        }
        foreach ($this->headers as $name => $value) {
            header("{$name}: {$value}");
        }
        echo $this->body();
    }
}
