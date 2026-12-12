"""Every route, in the order a reader scans them."""
from app.support.http import Response, Route

UP_PAGE = b"<!DOCTYPE html><html><head><title>Up</title></head><body>Application up</body></html>"


def up(_request):
    """Health: no auth, no database."""
    return Response(200, UP_PAGE, "text/html; charset=utf-8")


def routes(bookmarks, auth):
    return [
        Route("GET", "/up", up),
        Route("GET", "/api/bookmarks", bookmarks.index, [auth]),
        Route("POST", "/api/bookmarks", bookmarks.store, [auth]),
        Route("DELETE", "/api/bookmarks/{id}", bookmarks.destroy, [auth]),
    ]
