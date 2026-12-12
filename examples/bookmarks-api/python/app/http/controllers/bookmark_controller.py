"""GET/POST /api/bookmarks, DELETE /api/bookmarks/{id}: only ever the current user's bookmarks."""
from app.models.bookmark import Bookmark
from app.support.http import abort, json_response, no_content
from app.support.validator import validate

MAX_ID = 2**63 - 1
STORE_RULES = [
    ("url", [("required",), ("string",), ("url",), ("max", 2048)], None),
    ("title", [("string",), ("max", 255)], None),
    ("tags", [("array",), ("max", 20)], [("required",), ("string",), ("max", 50)]),
]
INDEX_RULES = [("tag", [("string",), ("max", 50)], None)]


class BookmarkController:
    def __init__(self, db):
        self.db = db

    def index(self, request):
        tag = validate(request.query(), INDEX_RULES)["tag"]
        bookmarks = Bookmark.for_user(self.db, request.user.id, tag)
        return json_response(200, {"data": [b.to_json() for b in bookmarks]})

    def store(self, request):
        data = validate(request.input(), STORE_RULES)
        bookmark = Bookmark.create(self.db, request.user.id, data["url"], data["title"], data["tags"] or [])
        return json_response(201, {"data": bookmark.to_json()})

    def destroy(self, request):
        bookmark_id = int(request.params["id"])   # the route only matches ASCII digits
        if bookmark_id > MAX_ID:
            abort(404)
        bookmark = Bookmark.find_for_user(self.db, bookmark_id, request.user.id)
        if bookmark is None:
            abort(404)
        bookmark.delete(self.db)
        return no_content()
