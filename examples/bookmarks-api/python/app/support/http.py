"""The bespoke HTTP core: request, responses, router and the kernel (a WSGI application)."""
import html
import json
import logging
import re
from http import HTTPStatus

from app.support.db import redact

MAX_BODY = 2 * 1024 * 1024
SECURITY_HEADERS = [("X-Content-Type-Options", "nosniff"), ("X-Frame-Options", "SAMEORIGIN")]
MESSAGES = {400: "Bad Request", 401: "Unauthenticated.", 413: "The POST data is too large.",
            500: "Server Error"}
log = logging.getLogger("app")


class HttpError(Exception):
    def __init__(self, status, message=None, headers=None):
        super().__init__(message)
        self.status = status
        self.message = message or MESSAGES.get(status) or HTTPStatus(status).phrase
        self.headers = headers or []


def abort(status, message=None):
    raise HttpError(status, message)


class InvalidJson(HttpError):
    def __init__(self):
        super().__init__(400, "The request body is not valid JSON.")


class ValidationError(Exception):
    def __init__(self, errors):
        super().__init__("validation failed")
        self.errors = errors


class Response:
    def __init__(self, status, body=b"", content_type=None, headers=None):
        self.status = status
        self.body = body
        self.headers = list(headers or [])
        if content_type:
            self.headers.append(("Content-Type", content_type))


def json_response(status, data):
    body = json.dumps(data, ensure_ascii=False, allow_nan=False, separators=(",", ":"))
    return Response(status, body.encode("utf-8"), "application/json")


def no_content():
    return Response(204)


# ---------------------------------------------------------------- decoding (strict)

def percent_decode(raw, plus_is_space=False):
    """Decode %XX strictly: bad escapes, invalid UTF-8 and NUL are a 400."""
    data = raw.encode("latin-1") if isinstance(raw, str) else raw
    out, i, n = bytearray(), 0, len(data)
    while i < n:
        b = data[i]
        if b == 0x25:   # %
            pair = data[i + 1:i + 3]
            if len(pair) != 2 or not all(c in b"0123456789abcdefABCDEF" for c in pair):
                abort(400)
            out.append(int(pair, 16))
            i += 3
            continue
        out.append(0x20 if plus_is_space and b == 0x2B else b)
        i += 1
    try:
        text = out.decode("utf-8")
    except UnicodeDecodeError:
        abort(400)
    if "\x00" in text:
        abort(400)
    return text


def parse_query(raw):
    """Only `&` separates; last value wins; `name[]` makes a list; values trimmed, empty is absent."""
    result = {}
    for piece in raw.split("&"):
        if not piece:
            continue
        key, _, value = piece.partition("=")
        key = percent_decode(key, True)
        value = percent_decode(value, True).strip()
        if key.endswith("[]") and len(key) > 2:
            items = result.setdefault(key[:-2], [])
            if not isinstance(items, list):
                items = result[key[:-2]] = []
            items.append(value or None)
        elif key:
            if value:
                result[key] = value
            else:
                result.pop(key, None)
    return result


def _reject_bad_strings(value, check):
    if isinstance(value, str):
        check(value)
    elif isinstance(value, list):
        for item in value:
            _reject_bad_strings(item, check)
    elif isinstance(value, dict):
        for key, item in value.items():
            check(key)
            _reject_bad_strings(item, check)


def _no_surrogates(text):
    try:
        text.encode("utf-8")
    except UnicodeEncodeError:
        raise InvalidJson() from None


def _no_nul(text):
    if "\x00" in text:
        abort(400)


def _bad_constant(_):
    raise ValueError("not JSON")


def normalise(value):
    """TrimStrings + ConvertEmptyStringsToNull, recursively."""
    if isinstance(value, str):
        value = value.strip()
        return value or None
    if isinstance(value, list):
        return [normalise(v) for v in value]
    if isinstance(value, dict):
        return {k: normalise(v) for k, v in value.items()}
    return value


# ---------------------------------------------------------------- request

class Request:
    def __init__(self, environ, method, path, params, body):
        self.environ = environ
        self.method = method
        self.path = path
        self.params = params
        self.body = body
        self.user = None

    def header(self, name):
        key = "HTTP_" + name.upper().replace("-", "_")
        if name.lower() == "content-type":
            key = "CONTENT_TYPE"
        return self.environ.get(key, "")

    def query(self):
        return parse_query(self.environ.get("QUERY_STRING", ""))

    def input(self):
        """The JSON body as a dict; anything that isn't a JSON object is empty input."""
        if "json" not in self.header("Content-Type").lower():
            return {}
        if not self.body.strip(b" \t\r\n"):
            return {}
        try:
            data = json.loads(self.body.decode("utf-8"), parse_constant=_bad_constant)
        except (UnicodeDecodeError, ValueError, RecursionError):
            raise InvalidJson() from None
        _reject_bad_strings(data, _no_surrogates)
        _reject_bad_strings(data, _no_nul)
        return normalise(data) if isinstance(data, dict) else {}


def wants_json(environ, path):
    if path.startswith("/api/"):
        return True
    accept = environ.get("HTTP_ACCEPT", "")
    preferred = _preferred_type(accept)
    if preferred is not None and ("/json" in preferred or "+json" in preferred):
        return True
    xhr = environ.get("HTTP_X_REQUESTED_WITH", "") == "XMLHttpRequest"
    return xhr and (not accept.strip() or preferred == "*/*")


def _preferred_type(accept):
    best, best_q = None, -1.0
    for part in accept.split(","):
        media, *params = [p.strip() for p in part.split(";")]
        if not media:
            continue
        q = 1.0
        for p in params:
            name, _, value = p.partition("=")
            if name.strip().lower() == "q":
                try:
                    q = float(value.strip())
                except ValueError:
                    q = 0.0
                if q != q:   # NaN
                    q = 0.0
        if q > best_q:
            best, best_q = media.lower(), q
    return best


# ---------------------------------------------------------------- router

class Route:
    def __init__(self, method, pattern, action, middleware=()):
        self.method = method
        self.pattern = pattern
        regex = re.sub(r"\{(\w+)\}", r"(?P<\1>[0-9]+)", pattern)
        self.regex = re.compile("^" + regex + "$")
        self.action = action
        self.middleware = list(middleware)


class Router:
    def __init__(self, routes):
        self.routes = routes

    def match(self, method, path):
        """Returns (route, params, allowed methods); route None when only the path matched."""
        allowed, found = set(), None
        lookup = "GET" if method == "HEAD" else method
        for route in self.routes:
            m = route.regex.match(path)
            if not m:
                continue
            allowed.add(route.method)
            if route.method == "GET":
                allowed.add("HEAD")
            if found is None and route.method == lookup:
                found = (route, m.groupdict())
        if found:
            return found[0], found[1], allowed
        return None, {}, allowed


# ---------------------------------------------------------------- kernel

class Kernel:
    """The WSGI application. Order: route → 413 → middleware (401) → input (400) → 422 → action."""

    def __init__(self, router, debug=False):
        self.router = router
        self.debug = debug

    def __call__(self, environ, start_response):
        method = environ.get("REQUEST_METHOD", "GET").upper()
        raw_path = _raw_path(environ)
        json_wanted = wants_json(environ, raw_path)
        try:
            path = percent_decode(raw_path)
            json_wanted = wants_json(environ, path)
            response = self.handle(environ, method, path)
        except HttpError as error:
            response = self.error(error.status, error.message, json_wanted, error.headers)
        except ValidationError as error:
            response = validation_response(error.errors)
        except Exception as error:   # one place turns the unexpected into a 500
            log.error("Unhandled %s: %s", type(error).__name__, redact(error))
            message = redact(error) if self.debug else "Server Error"
            response = self.error(500, message, json_wanted)

        headers = response.headers + SECURITY_HEADERS
        body = response.body
        if response.status != 204:
            headers.append(("Content-Length", str(len(body))))
        status = f"{response.status} {_phrase(response.status)}"
        start_response(status, headers)
        return [] if method == "HEAD" or response.status == 204 else [body]

    def handle(self, environ, method, path):
        if len(path) > 1:
            path = path.rstrip("/") or "/"
        route, params, allowed = self.router.match(method, path)
        allow = ", ".join(sorted(allowed))
        if not allowed:
            abort(404)
        if method == "OPTIONS":
            return Response(200, headers=[("Allow", allow)])
        if route is None:
            raise HttpError(405, headers=[("Allow", allow)])
        request = Request(environ, method, path, params, _read_body(environ))

        def run(index):
            if index < len(route.middleware):
                return route.middleware[index](request, lambda: run(index + 1))
            return route.action(request)

        return run(0)

    def error(self, status, message, json_wanted, headers=()):
        if json_wanted:
            response = json_response(status, {"message": message})
        else:
            text = html.escape(f"{status} {message}")
            page = (f"<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>{text}</title>"
                    f"</head><body><h1>{text}</h1></body></html>")
            response = Response(status, page.encode("utf-8"), "text/html; charset=utf-8")
        response.headers.extend(headers)
        return response


def validation_response(errors):
    messages = [m for field in errors.values() for m in field]
    message = messages[0]
    others = len(messages) - 1
    if others:
        message += f" (and {others} more error{'s' if others > 1 else ''})"
    return json_response(422, {"message": message, "errors": errors})


def _phrase(status):
    return "Server Error" if status == 500 else HTTPStatus(status).phrase


def _raw_path(environ):
    raw = environ.get("RAW_URI")
    if raw:
        if "://" in raw.split("?", 1)[0]:     # absolute-form request target
            raw = "/" + raw.split("://", 1)[1].partition("/")[2]
        return raw.split("?", 1)[0].split("#", 1)[0] or "/"
    # PEP 3333 PATH_INFO is already %-decoded as Latin-1: re-encode it so it decodes the same way.
    return environ.get("PATH_INFO", "/").replace("%", "%25") or "/"


def _read_body(environ):
    try:
        length = int(environ.get("CONTENT_LENGTH") or 0)
    except ValueError:
        length = 0
    if length > MAX_BODY:
        abort(413)
    stream = environ.get("wsgi.input")
    if stream is None:
        return b""
    chunked = "chunked" in environ.get("HTTP_TRANSFER_ENCODING", "").lower()
    if not length and not chunked:
        return b""
    body = stream.read(length if length and not chunked else MAX_BODY + 1)
    if len(body) > MAX_BODY:
        abort(413)
    return body
