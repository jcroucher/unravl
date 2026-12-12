# frozen_string_literal: true

require "test_helper"

class BookmarksTest < FeatureTest
  def test_store_returns_201_with_the_record
    acting_as(create_user)
    post_json "/api/bookmarks", { "url" => "https://example.com/a?b=1", "title" => " Example ", "tags" => ["ruby", " web "] }

    assert_status 201
    data = json["data"]
    assert_equal %w[id url title tags created_at], data.keys
    assert_kind_of Integer, data["id"]
    assert_equal "https://example.com/a?b=1", data["url"]
    assert_equal "Example", data["title"]
    assert_equal %w[ruby web], data["tags"]
    assert_match(/\A\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.000000Z\z/, data["created_at"])
    assert_equal "application/json", last_response.content_type
  end

  def test_store_defaults_title_to_null_and_tags_to_an_empty_list
    acting_as(create_user)
    post_json "/api/bookmarks", { "url" => "https://example.com" }
    assert_status 201
    assert_nil json["data"]["title"]
    assert_equal [], json["data"]["tags"]

    post_json "/api/bookmarks", { "url" => "https://example.com", "title" => [], "tags" => nil }
    assert_status 201
    assert_nil json["data"]["title"]
    assert_equal [], json["data"]["tags"]
  end

  def test_json_output_writes_slashes_and_non_ascii_as_themselves
    acting_as(create_user)
    post_json "/api/bookmarks", { "url" => "https://例え.jp/a/b", "title" => "Café <&>" }
    assert_status 201
    assert_includes last_response.body, '"url":"https://例え.jp/a/b"'
    assert_includes last_response.body, '"title":"Café <&>"'
  end

  def test_index_lists_own_bookmarks_newest_first
    ann = create_user
    bob = create_user("bob@example.com", "Bob")
    old = App::Bookmark.create(app.db, ann.id, url: "https://old.example", title: nil, tags: [], now: Time.utc(2026, 1, 1))
    new1 = App::Bookmark.create(app.db, ann.id, url: "https://new1.example", title: nil, tags: [], now: Time.utc(2026, 6, 1))
    new2 = App::Bookmark.create(app.db, ann.id, url: "https://new2.example", title: nil, tags: [], now: Time.utc(2026, 6, 1))
    App::Bookmark.create(app.db, bob.id, url: "https://bob.example", title: nil, tags: [], now: Time.utc(2026, 7, 1))

    acting_as(ann)
    get "/api/bookmarks"
    assert_status 200
    assert_equal [new2.id, new1.id, old.id], json["data"].map { _1["id"] }
    assert_equal "2026-01-01T00:00:00.000000Z", json["data"].last["created_at"]
  end

  def test_index_filters_by_tag
    user = acting_as(create_user)
    App::Bookmark.create(app.db, user.id, url: "https://a.example", title: nil, tags: %w[ruby web], now: Time.now)
    App::Bookmark.create(app.db, user.id, url: "https://b.example", title: nil, tags: %w[go], now: Time.now)
    App::Bookmark.create(app.db, user.id, url: "https://c.example", title: nil, tags: %w[Ruby], now: Time.now)

    get "/api/bookmarks?tag=ruby"
    assert_status 200
    assert_equal ["https://a.example"], json["data"].map { _1["url"] }

    get "/api/bookmarks?tag=nothing"
    assert_equal [], json["data"]

    get "/api/bookmarks?tag="
    assert_equal 3, json["data"].size
  end

  def test_tag_query_is_validated
    acting_as(create_user)
    get "/api/bookmarks?tag[]=ruby"
    assert_status 422
    assert_equal({ "tag" => ["The tag field must be a string."] }, json["errors"])

    get "/api/bookmarks?tag=#{'a' * 51}"
    assert_status 422
    assert_equal ["The tag field must not be greater than 50 characters."], json["errors"]["tag"]
  end

  def test_destroy_returns_204_with_no_body
    user = acting_as(create_user)
    bookmark = App::Bookmark.create(app.db, user.id, url: "https://a.example", title: nil, tags: [], now: Time.now)

    delete "/api/bookmarks/#{bookmark.id}"
    assert_status 204
    assert_equal "", last_response.body
    get "/api/bookmarks"
    assert_equal [], json["data"]

    delete "/api/bookmarks/#{bookmark.id}"
    assert_status 404
    assert_equal({ "message" => "Not Found" }, json)
  end

  def test_users_cannot_see_or_delete_each_others_bookmarks
    ann = create_user
    bob = create_user("bob@example.com", "Bob")
    anns = App::Bookmark.create(app.db, ann.id, url: "https://ann.example", title: nil, tags: ["x"], now: Time.now)

    acting_as(bob)
    get "/api/bookmarks"
    assert_equal [], json["data"]
    get "/api/bookmarks?tag=x"
    assert_equal [], json["data"]

    delete "/api/bookmarks/#{anns.id}"
    assert_status 404
    assert_equal({ "message" => "Not Found" }, json)

    acting_as(ann)
    get "/api/bookmarks"
    assert_equal [anns.id], json["data"].map { _1["id"] }
  end

  def test_bookmark_ids_allow_leading_zeros
    user = acting_as(create_user)
    bookmark = App::Bookmark.create(app.db, user.id, url: "https://a.example", title: nil, tags: [], now: Time.now)
    delete "/api/bookmarks/000#{bookmark.id}"
    assert_status 204
  end

  def test_a_tags_column_holding_something_else_is_a_logged_500
    user = acting_as(create_user)
    app.db.execute("INSERT INTO bookmarks (user_id, url, tags, created_at, updated_at) " \
                   "VALUES ($1, 'https://x.example', '[1]', now(), now())", user.id)
    log = capture_stderr { get "/api/bookmarks" }
    assert_status 500
    assert_equal({ "message" => "Server Error" }, json)
    assert_includes log, "not a list of strings"
  end
end
