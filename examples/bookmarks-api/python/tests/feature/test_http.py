import logging
from unittest import mock

from app.bootstrap import create_app
from app.models.bookmark import Bookmark
from tests.helpers import AppTestCase, test_config

BROWSER = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"


class HttpTest(AppTestCase):
    def setUp(self):
        super().setUp()
        _, self.token = self.acting_as()

    def test_up_needs_nothing(self):
        for target in ["/up", "/up?%ZZ", "/up?x=%00", "/up/"]:
            r = self.request("GET", target, headers={"Authorization": "Bearer junk"})
            self.assertEqual(r.status, 200, target)
        offline = create_app(test_config(DATABASE_URL="postgres://nobody:pw@127.0.0.1:1/none_test"))
        self.assertEqual(self.request("GET", "/up", app=offline).status, 200)
        self.assertIsNone(offline.db._pool)

    def test_security_headers_on_every_response(self):
        for method, target in [("GET", "/up"), ("GET", "/nope"), ("GET", "/api/bookmarks"), ("PUT", "/api/bookmarks")]:
            r = self.request(method, target)
            self.assertEqual(r.header("X-Content-Type-Options"), "nosniff")
            self.assertEqual(r.header("X-Frame-Options"), "SAMEORIGIN")

    def test_unknown_path_is_404_json_under_api(self):
        r = self.request("GET", "/api/nope")
        self.assertEqual(r.status, 404)
        self.assertEqual(r.json(), {"message": "Not Found"})
        self.assertEqual(r.header("Content-Type"), "application/json")

    def test_errors_outside_api_follow_accept(self):
        r = self.request("GET", "/nope", headers={"Accept": BROWSER})
        self.assertEqual(r.status, 404)
        self.assertIn("text/html", r.header("Content-Type"))
        self.assertIn(b"404 Not Found", r.body)
        self.assertEqual(self.request("GET", "/nope").header("Content-Type").split(";")[0], "text/html")
        for accept in ["application/json", "application/vnd.api+json", "text/html;q=0.5, application/json",
                       "text/html;q=x, application/json"]:
            r = self.request("GET", "/nope", headers={"Accept": accept})
            self.assertEqual(r.json(), {"message": "Not Found"}, accept)
        r = self.request("GET", "/nope", headers={"Accept": "text/html, application/json"})
        self.assertIn("text/html", r.header("Content-Type"))
        r = self.request("GET", "/nope", headers={"X-Requested-With": "XMLHttpRequest"})
        self.assertEqual(r.json(), {"message": "Not Found"})
        r = self.request("GET", "/nope", headers={"X-Requested-With": "XMLHttpRequest", "Accept": "*/*"})
        self.assertEqual(r.json(), {"message": "Not Found"})
        r = self.request("GET", "/nope", headers={"X-Requested-With": "XMLHttpRequest", "Accept": "text/html"})
        self.assertIn("text/html", r.header("Content-Type"))
        # a /api/ path is always JSON, even for a browser
        r = self.request("GET", "/api/nope", headers={"Accept": BROWSER})
        self.assertEqual(r.json(), {"message": "Not Found"})

    def test_html_error_page_is_escaped(self):
        r = self.request("GET", "/<script>", headers={"Accept": "text/html"})
        self.assertNotIn(b"<script>", r.body)

    def test_wrong_verb_is_405_with_allow(self):
        r = self.request("PUT", "/api/bookmarks")
        self.assertEqual(r.status, 405)
        self.assertEqual(r.header("Allow"), "GET, HEAD, POST")
        self.assertEqual(r.json(), {"message": "Method Not Allowed"})
        r = self.request("GET", "/api/bookmarks/1")
        self.assertEqual(r.status, 405)
        self.assertEqual(r.header("Allow"), "DELETE")
        r = self.request("POST", "/up")
        self.assertEqual(r.status, 405)
        self.assertEqual(r.header("Allow"), "GET, HEAD")

    def test_options(self):
        r = self.request("OPTIONS", "/api/bookmarks")
        self.assertEqual((r.status, r.body, r.header("Allow")), (200, b"", "GET, HEAD, POST"))
        r = self.request("OPTIONS", "/api/bookmarks/12")
        self.assertEqual((r.status, r.header("Allow")), (200, "DELETE"))
        self.assertEqual(self.request("OPTIONS", "/api/nope").status, 404)
        self.assertEqual(self.request("OPTIONS", "/api/bookmarks/abc").status, 404)

    def test_head_answers_like_get_without_body(self):
        get = self.request("GET", "/api/bookmarks", token=self.token)
        head = self.request("HEAD", "/api/bookmarks", token=self.token)
        self.assertEqual(head.status, 200)
        self.assertEqual(head.body, b"")
        self.assertEqual(head.header("Content-Length"), get.header("Content-Length"))
        self.assertEqual(head.header("Content-Type"), "application/json")
        self.assertEqual(self.request("HEAD", "/up").status, 200)

    def test_trailing_slashes_ignored_doubled_slashes_and_case_are_not(self):
        self.assertEqual(self.request("GET", "/api/bookmarks/", token=self.token).status, 200)
        self.assertEqual(self.request("GET", "/api/bookmarks///", token=self.token).status, 200)
        self.assertEqual(self.request("GET", "//api/bookmarks", token=self.token).status, 404)
        self.assertEqual(self.request("GET", "/api//bookmarks", token=self.token).status, 404)
        self.assertEqual(self.request("GET", "/API/bookmarks", token=self.token).status, 404)
        self.assertEqual(self.request("GET", "/api/x/../bookmarks", token=self.token).status, 404)

    def test_route_match_comes_before_auth(self):
        self.assertEqual(self.request("GET", "/api/nope").status, 404)
        self.assertEqual(self.request("PATCH", "/api/bookmarks").status, 405)
        self.assertEqual(self.request("DELETE", "/api/bookmarks/abc").status, 404)

    def test_malformed_input_is_400(self):
        for target in ["/api/bookmarks?tag=%ZZ", "/api/bookmarks?tag=%FF", "/api/bookmarks?tag=%00",
                       "/api/bookmarks?tag=%E2%82", "/api/bookmarks?%ZZ=x", "/api/bookmarks?tag=%"]:
            r = self.request("GET", target, token=self.token)
            self.assertEqual(r.status, 400, target)
            self.assertEqual(r.json(), {"message": "Bad Request"})
        for target in ["/api/bookmarks/%ZZ", "/api/bookmarks%FF", "/api/%00"]:
            r = self.request("GET", target)
            self.assertEqual(r.status, 400, target)
            self.assertEqual(r.json(), {"message": "Bad Request"})
        r = self.request("GET", "/x%FF", headers={"Accept": "text/html"})
        self.assertEqual(r.status, 400)
        self.assertIn(b"400 Bad Request", r.body)

    def test_malformed_query_needs_auth_first(self):
        self.assertEqual(self.request("GET", "/api/bookmarks?tag=%ZZ").status, 401)

    def test_semicolon_does_not_separate(self):
        r = self.request("GET", "/api/bookmarks?tag=a;tag=b", token=self.token)
        self.assertEqual(r.status, 200)

    def test_nul_in_json_string_is_400(self):
        r = self.request("POST", "/api/bookmarks", body='{"url": "https://e.example/\\u0000x"}',
                         headers={"Content-Type": "application/json"}, token=self.token)
        self.assertEqual(r.status, 400)
        self.assertEqual(r.json(), {"message": "Bad Request"})

    def test_invalid_json_is_400(self):
        bodies = [b"{", b"{'url': 1}", b'{"url": "x",}', b"{/*c*/}", b'{"url": NaN}', b'{"a": Infinity}',
                  b'{"a": -Infinity}', b'{"url": "\xff"}', b'{"url": "a\nb"}', b'{"url": "\\ud800"}',
                  b'{"\\udc00": 1}', b'{"a": ' + b"1" * 5000 + b"}", b"[" * 100000 + b"]" * 100000]
        for body in bodies:
            r = self.request("POST", "/api/bookmarks", body=body, headers={"Content-Type": "application/json"},
                             token=self.token)
            self.assertEqual(r.status, 400, body[:40])
            self.assertEqual(r.json(), {"message": "The request body is not valid JSON."})

    def test_invalid_json_needs_auth_first(self):
        r = self.request("POST", "/api/bookmarks", body=b"{", headers={"Content-Type": "application/json"})
        self.assertEqual(r.status, 401)

    def test_huge_numbers_are_not_a_500(self):
        r = self.request("POST", "/api/bookmarks", body=b'{"url": 1e400, "title": 1e400}',
                         headers={"Content-Type": "application/json"}, token=self.token)
        self.assertEqual(r.status, 422)

    def test_body_over_2_mib_is_413_before_auth(self):
        big = b'{"url": "' + b"a" * (2 * 1024 * 1024) + b'"}'
        r = self.request("POST", "/api/bookmarks", body=big, headers={"Content-Type": "application/json"})
        self.assertEqual(r.status, 413)
        self.assertEqual(r.json(), {"message": "The POST data is too large."})
        r = self.request("POST", "/api/bookmarks", body=b"{}", headers={"Content-Length": str(3 * 1024 * 1024)})
        self.assertEqual(r.status, 413)
        exactly = b'{"url": "' + b"a" * (2 * 1024 * 1024 - 11) + b'"}'
        self.assertEqual(len(exactly), 2 * 1024 * 1024)
        r = self.request("POST", "/api/bookmarks", body=exactly, headers={"Content-Type": "application/json"},
                         token=self.token)
        self.assertEqual(r.status, 422)

    def test_413_comes_after_route_match(self):
        big = b"x" * (3 * 1024 * 1024)
        self.assertEqual(self.request("POST", "/api/nope", body=big).status, 404)
        self.assertEqual(self.request("PUT", "/api/bookmarks", body=big).status, 405)

    def test_chunked_body_over_limit_is_413(self):
        big = b"x" * (2 * 1024 * 1024 + 1)
        r = self.request("POST", "/api/bookmarks", body=big, headers={"Transfer-Encoding": "chunked",
                                                                       "Content-Length": ""})
        self.assertEqual(r.status, 413)

    def test_unexpected_error_is_500_without_details(self):
        with mock.patch.object(Bookmark, "for_user", side_effect=RuntimeError("secret detail postgres://u:pw@h/db")), \
                self.assertLogs("app", level=logging.ERROR) as logs:
            r = self.request("GET", "/api/bookmarks", token=self.token)
        self.assertEqual(r.status, 500)
        self.assertEqual(r.json(), {"message": "Server Error"})
        self.assertNotIn("pw", "".join(logs.output))
        self.assertIn("[redacted]", "".join(logs.output))

    def test_database_down_is_500_not_a_hang(self):
        offline = create_app(test_config(DATABASE_URL="postgres://nobody:pw@127.0.0.1:1/none_test",
                                         DB_CONNECT_TIMEOUT="1"))
        import app.support.db as dbmod
        original = dbmod.ConnectionPool

        def quick(*args, **kwargs):   # the real pool, with a shorter wait than 15 s
            return original(*args, **{**kwargs, "timeout": 2})

        with mock.patch.object(dbmod, "ConnectionPool", side_effect=quick), \
                self.assertLogs("app", level=logging.ERROR) as logs:
            r = self.request("GET", "/api/bookmarks", headers={"Authorization": "Bearer 1|" + "a" * 64}, app=offline)
        offline.db.close()
        self.assertEqual(r.status, 500)
        self.assertNotIn("pw", "".join(logs.output))
