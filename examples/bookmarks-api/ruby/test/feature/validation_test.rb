# frozen_string_literal: true

require "test_helper"

class ValidationTest < FeatureTest
  def setup
    super
    acting_as(create_user)
  end

  def store(data)
    post_json "/api/bookmarks", data
    assert_status 422
    json
  end

  def test_url_is_required
    body = store({ "title" => "x" })
    assert_equal({ "message" => "The url field is required.", "errors" => { "url" => ["The url field is required."] } }, body)
    assert_equal ["The url field is required."], store({ "url" => "   " })["errors"]["url"]
    assert_equal ["The url field is required."], store({ "url" => [] })["errors"]["url"]
  end

  def test_url_must_be_a_valid_http_url
    ["ftp://example.com", "example.com", "https://", "http:///x", "https://example.com/a b", "javascript:alert(1)"].each do |url|
      assert_equal ["The url field must be a valid URL."], store({ "url" => url })["errors"]["url"], url
    end
  end

  def test_wrong_types
    body = store({ "url" => 123, "title" => true, "tags" => "ruby" })
    assert_equal({ "url" => ["The url field must be a string."], "title" => ["The title field must be a string."],
                   "tags" => ["The tags field must be an array."] }, body["errors"])
    assert_equal "The url field must be a string. (and 2 more errors)", body["message"]

    body = store({ "url" => ["https://example.com"], "tags" => {} })
    assert_equal ["The url field must be a string."], body["errors"]["url"]
    assert_equal ["The tags field must be an array."], body["errors"]["tags"]
    assert_equal ["The tags field must be an array."], store({ "url" => "https://a.example", "tags" => { "0" => "a" } })["errors"]["tags"]
  end

  def test_sizes_and_format_order
    long = "https://example.com/#{'a' * 2048}"
    body = store({ "url" => "#{long} x", "title" => "t" * 256 })
    assert_equal ["The url field must be a valid URL.", "The url field must not be greater than 2048 characters."], body["errors"]["url"]
    assert_equal ["The title field must not be greater than 255 characters."], body["errors"]["title"]
    assert_equal "The url field must be a valid URL. (and 2 more errors)", body["message"]
  end

  def test_tag_items_are_each_checked_after_the_list
    tags = Array.new(21) { "t#{_1}" }
    tags[1] = ""
    tags[2] = 5
    tags[3] = "x" * 51
    body = store({ "url" => "https://example.com", "tags" => tags })
    assert_equal %w[tags tags.1 tags.2 tags.3], body["errors"].keys
    assert_equal ["The tags field must not have more than 20 items."], body["errors"]["tags"]
    assert_equal ["The tags.1 field is required."], body["errors"]["tags.1"]
    assert_equal ["The tags.2 field must be a string."], body["errors"]["tags.2"]
    assert_equal ["The tags.3 field must not be greater than 50 characters."], body["errors"]["tags.3"]
    assert_equal "The tags field must not have more than 20 items. (and 3 more errors)", body["message"]

    assert_equal ["The tags.0 field is required."], store({ "url" => "https://example.com", "tags" => [nil] })["errors"]["tags.0"]
  end

  def test_one_more_error_is_singular
    body = store({ "title" => "t" * 256 })
    assert_equal "The url field is required. (and 1 more error)", body["message"]
  end

  def test_errors_follow_rule_order
    body = store({ "tags" => [1], "title" => 2 })
    assert_equal %w[url title tags.0], body["errors"].keys
  end
end
