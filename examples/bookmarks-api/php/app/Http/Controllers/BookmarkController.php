<?php

namespace App\Http\Controllers;

use App\Models\Bookmark;
use App\Support\Database;
use App\Support\HttpException;
use App\Support\Request;
use App\Support\Response;
use App\Support\Validator;

final class BookmarkController
{
    public function __construct(private Database $db)
    {
    }

    /** GET /api/bookmarks?tag= */
    public function index(Request $request): Response
    {
        $filter = Validator::validate($request->input(), ['tag' => ['string', 'max:50']]);
        $rows = Bookmark::forUser($this->db, (int) $request->user['id'], $filter['tag'] ?? null);

        return Response::json(200, ['data' => array_map(Bookmark::toResource(...), $rows)]);
    }

    /** POST /api/bookmarks */
    public function store(Request $request): Response
    {
        $data = Validator::validate($request->input(), [
            'url' => ['required', 'string', 'url', 'max:2048'],
            'title' => ['string', 'max:255'],
            'tags' => ['array'],
            'tags.*' => ['required', 'string', 'max:50'],
        ]);
        $row = Bookmark::create($this->db, (int) $request->user['id'], [
            'url' => $data['url'],
            'title' => $data['title'] ?? null,
            'tags' => $data['tags'] ?? [],
        ]);

        return Response::json(201, ['data' => Bookmark::toResource($row)]);
    }

    /** DELETE /api/bookmarks/{id}: someone else's bookmark is a 404, like a missing one. */
    public function destroy(Request $request, int $id): Response
    {
        $bookmark = Bookmark::find($this->db, $id);
        if ($bookmark === null || (int) $bookmark['user_id'] !== (int) $request->user['id']) {
            throw new HttpException(404);
        }
        Bookmark::delete($this->db, $id);

        return Response::noContent();
    }
}
