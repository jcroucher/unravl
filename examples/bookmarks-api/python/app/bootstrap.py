"""The one place things are wired: config → database → controllers → routes → kernel."""
from app.http.controllers.bookmark_controller import BookmarkController
from app.http.middleware.authenticate import authenticate
from app.routes.api import routes
from app.support.db import Database
from app.support.http import Kernel, Router


def create_app(config):
    db = Database(config)
    kernel = Kernel(Router(routes(BookmarkController(db), authenticate(db))), debug=config.app_debug)
    kernel.db = db
    kernel.config = config
    return kernel
