import re

from tests.helpers import AppTestCase

TIMESTAMP = re.compile(r"^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.000000Z$")


class BookmarkTest(AppTestCase):
    def setUp(self):
        super().setUp()
        self.user, self.token = self.acting_as("ann@example.com")

    def store(self, data, token=None):
        return self.request("POST", "/api/bookmarks", json_body=data, token=token or self.token)

    def test_store_returns_201_with_the_record(self):
        r = self.store({"url": "https://example.com/a", "title": "  Example  ", "tags": ["php", " go "]})
        self.assertEqual(r.status, 201)
        data = r.json()["data"]
        self.assertEqual(list(data), ["id", "url", "title", "tags", "created_at"])
        self.assertEqual(data["url"], "https://example.com/a")
        self.assertEqual(data["title"], "Example")
        self.assertEqual(data["tags"], ["php", "go"])
        self.assertRegex(data["created_at"], TIMESTAMP)

    def test_title_and_tags_default_to_null_and_empty_list(self):
        r = self.store({"url": "https://example.com"})
        self.assertEqual(r.status, 201)
        self.assertIsNone(r.json()["data"]["title"])
        self.assertEqual(r.json()["data"]["tags"], [])
        r = self.store({"url": "https://example.com", "title": "", "tags": []})
        self.assertIsNone(r.json()["data"]["title"])
        self.assertEqual(r.json()["data"]["tags"], [])

    def test_extra_fields_are_ignored(self):
        r = self.store({"url": "https://example.com", "id": 999, "user_id": 42})
        self.assertEqual(r.status, 201)
        self.assertNotEqual(r.json()["data"]["id"], 999)

    def test_index_lists_own_bookmarks_newest_first(self):
        ids = [self.store({"url": f"https://example.com/{i}"}).json()["data"]["id"] for i in range(3)]
        r = self.request("GET", "/api/bookmarks", token=self.token)
        self.assertEqual(r.status, 200)
        self.assertEqual([b["id"] for b in r.json()["data"]], list(reversed(ids)))

    def test_index_is_empty_list_with_no_bookmarks(self):
        r = self.request("GET", "/api/bookmarks", token=self.token)
        self.assertEqual(r.json(), {"data": []})

    def test_index_filters_by_tag(self):
        self.store({"url": "https://a.example", "tags": ["php", "web"]})
        b = self.store({"url": "https://b.example", "tags": ["go"]}).json()["data"]
        self.store({"url": "https://c.example"})
        r = self.request("GET", "/api/bookmarks?tag=go", token=self.token)
        self.assertEqual([x["id"] for x in r.json()["data"]], [b["id"]])
        r = self.request("GET", "/api/bookmarks?tag=Go", token=self.token)
        self.assertEqual(r.json()["data"], [])
        r = self.request("GET", "/api/bookmarks?tag=%20go%20", token=self.token)
        self.assertEqual(len(r.json()["data"]), 1)
        r = self.request("GET", "/api/bookmarks?tag=", token=self.token)
        self.assertEqual(len(r.json()["data"]), 3)
        r = self.request("GET", "/api/bookmarks?tag=php&tag=go", token=self.token)   # last wins
        self.assertEqual([x["id"] for x in r.json()["data"]], [b["id"]])

    def test_tag_filter_with_spaces_and_plus(self):
        self.store({"url": "https://a.example", "tags": ["c++", "two words"]})
        r = self.request("GET", "/api/bookmarks?tag=c%2B%2B", token=self.token)
        self.assertEqual(len(r.json()["data"]), 1)
        r = self.request("GET", "/api/bookmarks?tag=two+words", token=self.token)
        self.assertEqual(len(r.json()["data"]), 1)

    def test_tag_filter_validation(self):
        r = self.request("GET", "/api/bookmarks?tag[]=go", token=self.token)
        self.assertEqual(r.status, 422)
        self.assertEqual(r.json(), {"message": "The tag field must be a string.",
                                    "errors": {"tag": ["The tag field must be a string."]}})
        r = self.request("GET", "/api/bookmarks?tag=" + "a" * 51, token=self.token)
        self.assertEqual(r.json()["errors"]["tag"], ["The tag field must not be greater than 50 characters."])

    def test_destroy_deletes_and_returns_204(self):
        b = self.store({"url": "https://example.com"}).json()["data"]
        r = self.request("DELETE", f"/api/bookmarks/{b['id']}", token=self.token)
        self.assertEqual(r.status, 204)
        self.assertEqual(r.body, b"")
        self.assertEqual(self.request("GET", "/api/bookmarks", token=self.token).json()["data"], [])
        r = self.request("DELETE", f"/api/bookmarks/{b['id']}", token=self.token)
        self.assertEqual(r.status, 404)
        self.assertEqual(r.json(), {"message": "Not Found"})

    def test_destroy_with_leading_zeros(self):
        b = self.store({"url": "https://example.com"}).json()["data"]
        r = self.request("DELETE", f"/api/bookmarks/00{b['id']}", token=self.token)
        self.assertEqual(r.status, 204)

    def test_bad_ids_are_404(self):
        for bad in ["abc", "+5", "-1", "%205", "5.0", "0x1", "99999999999999999999", "9223372036854775808"]:
            r = self.request("DELETE", f"/api/bookmarks/{bad}", token=self.token)
            self.assertEqual(r.status, 404, bad)
            self.assertEqual(r.json(), {"message": "Not Found"})

    def test_users_never_see_or_delete_each_others_bookmarks(self):
        mine = self.store({"url": "https://mine.example", "tags": ["x"]}).json()["data"]
        _, bob = self.acting_as("bob@example.com")
        theirs = self.store({"url": "https://theirs.example", "tags": ["x"]}, token=bob).json()["data"]

        listed = self.request("GET", "/api/bookmarks", token=bob).json()["data"]
        self.assertEqual([b["id"] for b in listed], [theirs["id"]])
        listed = self.request("GET", "/api/bookmarks?tag=x", token=bob).json()["data"]
        self.assertEqual([b["id"] for b in listed], [theirs["id"]])

        r = self.request("DELETE", f"/api/bookmarks/{mine['id']}", token=bob)
        self.assertEqual(r.status, 404)
        self.assertEqual(r.json(), {"message": "Not Found"})
        listed = self.request("GET", "/api/bookmarks", token=self.token).json()["data"]
        self.assertEqual([b["id"] for b in listed], [mine["id"]])

    def test_unicode_and_slashes_written_as_themselves(self):
        r = self.store({"url": "https://例え.jp/a?b=<c>&d", "title": "Café"})
        self.assertEqual(r.status, 201)
        self.assertIn("https://例え.jp/a?b=<c>&d".encode(), r.body)
        self.assertIn("Café".encode(), r.body)


class BookmarkValidationTest(AppTestCase):
    def setUp(self):
        super().setUp()
        _, self.token = self.acting_as()

    def store(self, data):
        return self.request("POST", "/api/bookmarks", json_body=data, token=self.token)

    def errors(self, data):
        r = self.store(data)
        self.assertEqual(r.status, 422, r.body)
        return r.json()

    def test_url_is_required(self):
        for data in [{}, {"url": None}, {"url": ""}, {"url": "   "}, {"url": []}]:
            body = self.errors(data)
            self.assertEqual(body, {"message": "The url field is required.",
                                    "errors": {"url": ["The url field is required."]}})

    def test_message_counts_other_errors(self):
        body = self.errors({"title": 5, "tags": "x"})
        self.assertEqual(body["errors"], {
            "url": ["The url field is required."],
            "title": ["The title field must be a string."],
            "tags": ["The tags field must be an array."],
        })
        self.assertEqual(body["message"], "The url field is required. (and 2 more errors)")
        body = self.errors({"title": 5, "url": "https://example.com"})
        self.assertEqual(body["message"], "The title field must be a string.")
        body = self.errors({"title": 5})
        self.assertEqual(body["message"], "The url field is required. (and 1 more error)")

    def test_url_types_and_format(self):
        for value in [5, True, {"a": 1}, ["https://x.example"], 1.5]:
            self.assertEqual(self.errors({"url": value})["errors"]["url"], ["The url field must be a string."], value)
        bad = ["example.com", "ftp://example.com", "https://", "http:///x", "https://example.com/a b",
               "https://exa_mple.com", "javascript:alert(1)", "https://example.com:", "https://[::1",
               "https://ex..ample.com", "https://example.com/\u0001"]
        for value in bad:
            self.assertEqual(self.errors({"url": value})["errors"]["url"], ["The url field must be a valid URL."], value)
        good = ["https://例え.jp", "https://example.com:99999", "HTTP://EXAMPLE.COM", "http://localhost",
                "http://user:pass@example.com/p?q=1#f", "http://127.0.0.1:8000/x", "http://[::1]:80/",
                "https://a-b.example.com/path/to?x=1&y=2"]
        for value in good:
            self.assertEqual(self.store({"url": value}).status, 201, value)

    def test_url_format_then_size(self):
        long_bad = "https://exa mple.com/" + "a" * 2048
        self.assertEqual(self.errors({"url": long_bad})["errors"]["url"], [
            "The url field must be a valid URL.",
            "The url field must not be greater than 2048 characters."])

    def test_title_max(self):
        self.assertEqual(self.store({"url": "https://e.example", "title": "é" * 255}).status, 201)
        self.assertEqual(self.errors({"url": "https://e.example", "title": "a" * 256})["errors"]["title"],
                         ["The title field must not be greater than 255 characters."])

    def test_tags_shape_and_items(self):
        self.assertEqual(self.errors({"url": "https://e.example", "tags": {"0": "a"}})["errors"]["tags"],
                         ["The tags field must be an array."])
        self.assertEqual(self.errors({"url": "https://e.example", "tags": {}})["errors"]["tags"],
                         ["The tags field must be an array."])
        body = self.errors({"url": "https://e.example", "tags": ["ok", "", None, 5, "a" * 51, ["x"], "  "]})
        self.assertEqual(body["errors"], {
            "tags.1": ["The tags.1 field is required."],
            "tags.2": ["The tags.2 field is required."],
            "tags.3": ["The tags.3 field must be a string."],
            "tags.4": ["The tags.4 field must not be greater than 50 characters."],
            "tags.5": ["The tags.5 field must be a string."],
            "tags.6": ["The tags.6 field is required."],
        })
        self.assertEqual(body["message"], "The tags.1 field is required. (and 5 more errors)")

    def test_too_many_tags_still_checks_items(self):
        body = self.errors({"url": "https://e.example", "tags": ["t"] * 20 + [5]})
        self.assertEqual(list(body["errors"]), ["tags", "tags.20"])
        self.assertEqual(body["errors"]["tags"], ["The tags field must not have more than 20 items."])

    def test_numbers_are_not_strings(self):
        body = self.errors({"url": "https://e.example", "title": 2026})
        self.assertEqual(body["errors"]["title"], ["The title field must be a string."])
        self.assertEqual(self.store({"url": "https://e.example", "title": "2026"}).status, 201)

    def test_non_object_json_is_empty_input(self):
        for body in ["[]", '"x"', "5", "null", "", "   ", "[{\"url\": \"https://e.example\"}]"]:
            r = self.request("POST", "/api/bookmarks", body=body, token=self.token,
                             headers={"Content-Type": "application/json"})
            self.assertEqual(r.status, 422, body)
            self.assertEqual(r.json()["errors"], {"url": ["The url field is required."]})

    def test_form_body_is_empty_input(self):
        r = self.request("POST", "/api/bookmarks", body="url=https%3A%2F%2Fe.example", token=self.token,
                         headers={"Content-Type": "application/x-www-form-urlencoded"})
        self.assertEqual(r.status, 422)
