<?php

declare(strict_types=1);

namespace Bookmarks;

use Bookmarks\Http\HttpError;
use Bookmarks\Http\Request;
use Bookmarks\Http\Response;
use PDO;

final class App
{
    public const MAX_URL_LENGTH = 2048;
    public const MAX_TITLE_LENGTH = 255;
    public const MAX_TAG_LENGTH = 50;
    public const MAX_TAGS = 20;

    private Users $users;
    private Bookmarks $bookmarks;

    public function __construct(PDO $pdo)
    {
        $this->users = new Users($pdo);
        $this->bookmarks = new Bookmarks($pdo);
    }

    public function handle(Request $request): Response
    {
        try {
            return $this->route($request);
        } catch (HttpError $e) {
            return $e->toResponse();
        } catch (\Throwable $e) {
            error_log((string) $e);

            return Response::json(['message' => 'Server Error'], 500);
        }
    }

    private function route(Request $request): Response
    {
        $path = rtrim($request->path, '/');

        if ($path === '/api/bookmarks') {
            return match ($request->method) {
                'GET', 'HEAD' => $this->index($request),
                'POST' => $this->store($request),
                default => throw $this->methodNotAllowed('GET, HEAD, POST'),
            };
        }

        if (preg_match('#^/api/bookmarks/([^/]+)$#', $path, $m) === 1) {
            if ($request->method !== 'DELETE') {
                throw $this->methodNotAllowed('DELETE');
            }

            return $this->destroy($request, $m[1]);
        }

        throw new HttpError(404, 'Not Found');
    }

    private function index(Request $request): Response
    {
        $user = $this->authenticate($request);

        $tag = $request->query['tag'] ?? null;
        if ($tag !== null && !is_string($tag)) {
            throw HttpError::validation(['tag' => ['The tag filter must be a single string.']]);
        }
        $tag = $tag === null ? null : trim($tag);

        $items = $this->bookmarks->listFor($user['id'], $tag === '' ? null : $tag);

        return Response::json(['data' => $items]);
    }

    private function store(Request $request): Response
    {
        $user = $this->authenticate($request);
        $input = $this->jsonBody($request);
        [$url, $title, $tags] = $this->validateBookmark($input);

        $bookmark = $this->bookmarks->create($user['id'], $url, $title, $tags);

        return Response::json(['data' => $bookmark], 201);
    }

    private function destroy(Request $request, string $id): Response
    {
        $user = $this->authenticate($request);

        // Someone else's bookmark gets the same 404 as a missing one, so ids
        // belonging to other users can't be probed.
        if (preg_match('/^[1-9][0-9]{0,17}$/', $id) !== 1 || !$this->bookmarks->delete($user['id'], (int) $id)) {
            throw new HttpError(404, 'Bookmark not found.');
        }

        return Response::noContent();
    }

    /** @return array{id:int,email:string,name:string} */
    private function authenticate(Request $request): array
    {
        $token = $request->bearerToken();
        $user = $token === null ? null : $this->users->findByToken($token);
        if ($user === null) {
            throw new HttpError(401, 'Unauthenticated.', headers: ['WWW-Authenticate' => 'Bearer']);
        }
        $user['id'] = (int) $user['id'];

        return $user;
    }

    /** @return array<string,mixed> */
    private function jsonBody(Request $request): array
    {
        if (trim($request->body) === '') {
            return [];
        }
        try {
            $data = json_decode($request->body, true, 32, JSON_THROW_ON_ERROR);
        } catch (\JsonException) {
            throw new HttpError(400, 'Request body is not valid JSON.');
        }
        if (!is_array($data) || ($data !== [] && array_is_list($data))) {
            throw new HttpError(400, 'Request body must be a JSON object.');
        }

        return $data;
    }

    /**
     * @param array<string,mixed> $input
     * @return array{0:string,1:?string,2:list<string>}
     */
    private function validateBookmark(array $input): array
    {
        $errors = [];

        $url = $input['url'] ?? null;
        if ($url === null || (is_string($url) && trim($url) === '')) {
            $errors['url'][] = 'The url field is required.';
        } elseif (!is_string($url)) {
            $errors['url'][] = 'The url field must be a string.';
        } else {
            $url = trim($url);
            if (mb_strlen($url) > self::MAX_URL_LENGTH) {
                $errors['url'][] = 'The url field must not be greater than ' . self::MAX_URL_LENGTH . ' characters.';
            } elseif (!self::isHttpUrl($url)) {
                $errors['url'][] = 'The url field must be a valid http or https URL.';
            }
        }

        $title = $input['title'] ?? null;
        if ($title !== null) {
            if (!is_string($title)) {
                $errors['title'][] = 'The title field must be a string.';
            } else {
                $title = trim($title);
                if ($title === '') {
                    $title = null;
                } elseif (mb_strlen($title) > self::MAX_TITLE_LENGTH) {
                    $errors['title'][] = 'The title field must not be greater than ' . self::MAX_TITLE_LENGTH . ' characters.';
                }
            }
        }

        $tags = $input['tags'] ?? [];
        $cleanTags = [];
        if (!is_array($tags) || !array_is_list($tags)) {
            $errors['tags'][] = 'The tags field must be a list of strings.';
        } elseif (count($tags) > self::MAX_TAGS) {
            $errors['tags'][] = 'The tags field must not have more than ' . self::MAX_TAGS . ' items.';
        } else {
            foreach ($tags as $i => $tag) {
                if (!is_string($tag)) {
                    $errors["tags.{$i}"][] = "The tags.{$i} field must be a string.";
                    continue;
                }
                $tag = trim($tag);
                if ($tag === '') {
                    $errors["tags.{$i}"][] = "The tags.{$i} field must not be empty.";
                } elseif (mb_strlen($tag) > self::MAX_TAG_LENGTH) {
                    $errors["tags.{$i}"][] = "The tags.{$i} field must not be greater than " . self::MAX_TAG_LENGTH . ' characters.';
                } elseif (!in_array($tag, $cleanTags, true)) {
                    $cleanTags[] = $tag;
                }
            }
        }

        if ($errors !== []) {
            throw HttpError::validation($errors);
        }

        return [$url, $title, $cleanTags];
    }

    private static function isHttpUrl(string $url): bool
    {
        if (preg_match('/\s/u', $url) === 1) {
            return false;
        }
        $parts = parse_url($url);

        return is_array($parts)
            && in_array(strtolower($parts['scheme'] ?? ''), ['http', 'https'], true)
            && ($parts['host'] ?? '') !== '';
    }

    private function methodNotAllowed(string $allow): HttpError
    {
        return new HttpError(405, 'Method Not Allowed', headers: ['Allow' => $allow]);
    }
}
