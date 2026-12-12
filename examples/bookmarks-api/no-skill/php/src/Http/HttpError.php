<?php

declare(strict_types=1);

namespace Bookmarks\Http;

final class HttpError extends \RuntimeException
{
    /** @param array<string,list<string>> $errors */
    public function __construct(
        public readonly int $status,
        string $message,
        public readonly array $errors = [],
        public readonly array $headers = [],
    ) {
        parent::__construct($message);
    }

    public static function validation(array $errors): self
    {
        $first = reset($errors)[0];
        $extra = count($errors, COUNT_RECURSIVE) - count($errors) - 1;
        $message = $extra > 0 ? "{$first} (and {$extra} more error" . ($extra > 1 ? 's' : '') . ')' : $first;

        return new self(422, $message, $errors);
    }

    public function toResponse(): Response
    {
        $body = ['message' => $this->getMessage()];
        if ($this->errors !== []) {
            $body['errors'] = $this->errors;
        }

        return Response::json($body, $this->status, $this->headers);
    }
}
