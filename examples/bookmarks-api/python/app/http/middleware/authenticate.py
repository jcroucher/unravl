"""Bearer token guard (auth-tokens.md): resolves request.user or answers 401."""
import hmac
import re

from app.models.personal_access_token import PersonalAccessToken, sha256
from app.models.user import User
from app.support.http import abort

_TOKEN = re.compile(r"([0-9]+)\|([0-9a-f]{64})")
_MAX_ID = 2**63 - 1


def bearer_token(header):
    scheme, _, token = header.strip().partition(" ")
    token = token.strip()
    if scheme.lower() != "bearer" or not token or " " in token or "," in token:
        return None
    return token


def authenticate(db):
    def middleware(request, next):
        token = bearer_token(request.header("Authorization"))
        match = _TOKEN.fullmatch(token) if token else None
        if not match or int(match.group(1)) > _MAX_ID:
            abort(401)   # shape checked before any query
        record = PersonalAccessToken.find(db, int(match.group(1)))
        if record is None or not hmac.compare_digest(record.token.encode(), sha256(match.group(2)).encode()):
            abort(401)
        user = User.find(db, record.user_id)
        if user is None:
            abort(401)
        record.touch(db)
        request.user = user
        return next()
    return middleware
