require_relative "test_helper"

class AuthenticationTest < ApiTest
  def test_missing_token_is_rejected
    get "/api/bookmarks"
    assert_equal 401, last_response.status
    assert_equal "Unauthenticated.", json_body["message"]
  end

  def test_invalid_token_is_rejected
    user_with_token
    authed("nope")
    get "/api/bookmarks"
    assert_equal 401, last_response.status
  end

  def test_non_bearer_scheme_is_rejected
    token = user_with_token
    header "Authorization", "Basic #{token}"
    get "/api/bookmarks"
    assert_equal 401, last_response.status
  end

  def test_every_endpoint_requires_auth
    post_json "/api/bookmarks", { url: "https://example.com" }
    assert_equal 401, last_response.status
    delete "/api/bookmarks/1"
    assert_equal 401, last_response.status
  end

  def test_valid_token_is_accepted
    authed(user_with_token)
    get "/api/bookmarks"
    assert_equal 200, last_response.status
    assert_equal({ "data" => [] }, json_body)
    assert_equal "application/json", last_response.content_type
  end
end

class CreateBookmarkTest < ApiTest
  def setup
    super
    authed(user_with_token)
  end

  def test_creates_bookmark_with_all_fields
    post_json "/api/bookmarks", { url: "https://ruby-lang.org", title: "Ruby", tags: %w[ruby lang] }
    assert_equal 201, last_response.status
    data = json_body["data"]
    assert_kind_of Integer, data["id"]
    assert_equal "https://ruby-lang.org", data["url"]
    assert_equal "Ruby", data["title"]
    assert_equal %w[ruby lang], data["tags"]
    assert_match(/\A\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z\z/, data["created_at"])
    assert_equal %w[created_at id tags title url], data.keys.sort
  end

  def test_title_and_tags_default_to_null_and_empty
    post_json "/api/bookmarks", { url: "https://example.com" }
    assert_equal 201, last_response.status
    assert_nil json_body["data"]["title"]
    assert_equal [], json_body["data"]["tags"]
  end

  def test_explicit_nulls_are_accepted
    post_json "/api/bookmarks", { url: "https://example.com", title: nil, tags: nil }
    assert_equal 201, last_response.status
    assert_nil json_body["data"]["title"]
    assert_equal [], json_body["data"]["tags"]
  end

  def test_tags_are_trimmed_and_deduplicated
    post_json "/api/bookmarks", { url: "https://example.com", tags: [" a ", "b", "a"] }
    assert_equal 201, last_response.status
    assert_equal %w[a b], json_body["data"]["tags"]
  end

  def test_url_is_required
    post_json "/api/bookmarks", { title: "No url" }
    assert_equal 422, last_response.status
    assert json_body["errors"].key?("url")
    assert json_body["message"]
  end

  def test_empty_body_is_a_validation_error
    post "/api/bookmarks", "", "CONTENT_TYPE" => "application/json"
    assert_equal 422, last_response.status
    assert json_body["errors"].key?("url")
  end

  def test_url_must_be_http_or_https
    ["not a url", "ftp://example.com", "javascript:alert(1)", "https://", 42].each do |url|
      post_json "/api/bookmarks", { url: url }
      assert_equal 422, last_response.status, "expected #{url.inspect} to be rejected"
      assert json_body["errors"].key?("url")
    end
  end

  def test_url_length_is_limited
    post_json "/api/bookmarks", { url: "https://example.com/#{'a' * 2100}" }
    assert_equal 422, last_response.status
  end

  def test_title_must_be_a_short_string
    post_json "/api/bookmarks", { url: "https://example.com", title: 5 }
    assert_equal 422, last_response.status
    assert json_body["errors"].key?("title")
    post_json "/api/bookmarks", { url: "https://example.com", title: "x" * 256 }
    assert_equal 422, last_response.status
  end

  def test_tags_must_be_a_list
    post_json "/api/bookmarks", { url: "https://example.com", tags: "ruby" }
    assert_equal 422, last_response.status
    assert json_body["errors"].key?("tags")
  end

  def test_tags_must_be_short_non_empty_strings
    post_json "/api/bookmarks", { url: "https://example.com", tags: ["ok", 1, "", "x" * 51] }
    assert_equal 422, last_response.status
    assert_equal %w[tags.1 tags.2 tags.3], json_body["errors"].keys.sort
  end

  def test_too_many_tags
    post_json "/api/bookmarks", { url: "https://example.com", tags: (1..21).map { |i| "t#{i}" } }
    assert_equal 422, last_response.status
  end

  def test_body_must_be_an_object
    post_json "/api/bookmarks", ["https://example.com"]
    assert_equal 422, last_response.status
  end

  def test_malformed_json
    post "/api/bookmarks", "{nope", "CONTENT_TYPE" => "application/json"
    assert_equal 400, last_response.status
  end

  def test_nothing_is_saved_on_validation_failure
    post_json "/api/bookmarks", { url: "bad", tags: ["a"] }
    get "/api/bookmarks"
    assert_equal [], json_body["data"]
  end
end

class ListBookmarksTest < ApiTest
  def setup
    super
    authed(user_with_token)
  end

  def create(url, tags = [])
    post_json "/api/bookmarks", { url: url, tags: tags }
    assert_equal 201, last_response.status
    json_body["data"]
  end

  def test_lists_newest_first
    first = create("https://one.example")
    second = create("https://two.example")
    third = create("https://three.example")
    get "/api/bookmarks"
    assert_equal [third["id"], second["id"], first["id"]], json_body["data"].map { |b| b["id"] }
  end

  def test_listed_bookmark_matches_created_one
    created = create("https://one.example", %w[x y])
    get "/api/bookmarks"
    assert_equal [created], json_body["data"]
  end

  def test_filters_by_tag
    a = create("https://a.example", %w[ruby web])
    create("https://b.example", %w[python])
    c = create("https://c.example", %w[ruby])
    get "/api/bookmarks", tag: "ruby"
    assert_equal [c["id"], a["id"]], json_body["data"].map { |b| b["id"] }
    # Filtered results still include all of each bookmark's tags.
    assert_equal %w[ruby web], json_body["data"].last["tags"]
  end

  def test_tag_filter_with_no_matches
    create("https://a.example", %w[ruby])
    get "/api/bookmarks", tag: "go"
    assert_equal [], json_body["data"]
  end

  def test_empty_tag_filter_is_ignored
    create("https://a.example", %w[ruby])
    get "/api/bookmarks", tag: ""
    assert_equal 1, json_body["data"].size
  end
end

class DeleteBookmarkTest < ApiTest
  def setup
    super
    authed(user_with_token)
  end

  def test_deletes_own_bookmark
    post_json "/api/bookmarks", { url: "https://example.com", tags: ["a"] }
    id = json_body["data"]["id"]
    delete "/api/bookmarks/#{id}"
    assert_equal 204, last_response.status
    assert_empty last_response.body
    get "/api/bookmarks"
    assert_equal [], json_body["data"]
  end

  def test_deleting_twice_is_not_found
    post_json "/api/bookmarks", { url: "https://example.com" }
    id = json_body["data"]["id"]
    delete "/api/bookmarks/#{id}"
    delete "/api/bookmarks/#{id}"
    assert_equal 404, last_response.status
  end

  def test_unknown_and_malformed_ids_are_not_found
    delete "/api/bookmarks/999"
    assert_equal 404, last_response.status
    delete "/api/bookmarks/abc"
    assert_equal 404, last_response.status
  end
end

class IsolationTest < ApiTest
  def test_users_only_see_and_delete_their_own_bookmarks
    ann = user_with_token("ann@example.com", "Ann")
    bob = user_with_token("bob@example.com", "Bob")

    authed(ann)
    post_json "/api/bookmarks", { url: "https://ann.example", tags: ["shared"] }
    ann_id = json_body["data"]["id"]

    authed(bob)
    post_json "/api/bookmarks", { url: "https://bob.example", tags: ["shared"] }
    bob_id = json_body["data"]["id"]

    get "/api/bookmarks"
    assert_equal [bob_id], json_body["data"].map { |b| b["id"] }
    get "/api/bookmarks", tag: "shared"
    assert_equal [bob_id], json_body["data"].map { |b| b["id"] }

    delete "/api/bookmarks/#{ann_id}"
    assert_equal 404, last_response.status

    authed(ann)
    get "/api/bookmarks"
    assert_equal [ann_id], json_body["data"].map { |b| b["id"] }
  end

  def test_multiple_tokens_for_one_user_see_same_bookmarks
    t1 = user_with_token
    t2 = user_with_token
    refute_equal t1, t2
    authed(t1)
    post_json "/api/bookmarks", { url: "https://example.com" }
    authed(t2)
    get "/api/bookmarks"
    assert_equal 1, json_body["data"].size
  end
end

class RoutingTest < ApiTest
  def test_unknown_route_is_json_404
    get "/nope"
    assert_equal 404, last_response.status
    assert_equal "Not Found", json_body["message"]
  end

  def test_wrong_method_is_405
    authed(user_with_token)
    put "/api/bookmarks"
    assert_equal 405, last_response.status
    get "/api/bookmarks/1"
    assert_equal 405, last_response.status
  end
end
