# frozen_string_literal: true

require "test_helper"
require "rack/lint"

class HttpTest < FeatureTest
  # A request exactly as sent (rack-test would clean up a malformed path).
  def raw(method, path, query: "", body: "", headers: {})
    env = Rack::MockRequest.env_for("/", method:, input: body).merge(headers)
    env["PATH_INFO"] = path.b
    env["QUERY_STRING"] = query.b
    status, hdrs, chunks = app.call(env)
    text = +""
    chunks.each { text << _1 }
    [status, hdrs, text]
  end

  def authed
    @authed ||= { "HTTP_AUTHORIZATION" => "Bearer #{token_for(create_user)}" }
  end

  def test_up_is_200_without_auth_database_or_valid_input
    get "/up"
    assert_status 200
    assert_equal({ "status" => "up" }, json)
    assert_equal 200, raw("GET", "/up", query: "x=%ZZ&y=%00").first
    assert_equal 200, raw("GET", "/up", body: "{bad", headers: { "CONTENT_TYPE" => "application/json" }).first
    broken = App.create(TEST_ENV.merge("DATABASE_URL" => "postgres://u:p@127.0.0.1:1/nowhere_test"))
    assert_equal 200, broken.call(Rack::MockRequest.env_for("/up")).first
  end

  def test_every_response_has_the_security_headers
    get "/up"
    assert_equal "nosniff", last_response.headers["x-content-type-options"]
    assert_equal "SAMEORIGIN", last_response.headers["x-frame-options"]
    get "/nope"
    assert_equal "nosniff", last_response.headers["x-content-type-options"]
  end

  def test_unknown_paths_are_404_before_auth
    get "/api/nope"
    assert_status 404
    assert_equal({ "message" => "Not Found" }, json)
    get "//api/bookmarks"
    assert_status 404
    get "/API/bookmarks"
    assert_status 404
  end

  def test_errors_outside_api_follow_accept
    get "/nope", {}, { "HTTP_ACCEPT" => "text/html" }
    assert_status 404
    assert_equal "text/html; charset=utf-8", last_response.content_type
    assert_includes last_response.body, "Not Found"

    get "/nope", {}, { "HTTP_ACCEPT" => "application/json" }
    assert_equal({ "message" => "Not Found" }, json)
    get "/nope", {}, { "HTTP_ACCEPT" => "text/html, application/json" }
    assert_equal "text/html; charset=utf-8", last_response.content_type
    get "/nope", {}, { "HTTP_ACCEPT" => "text/html;q=0.5, application/vnd.api+json" }
    assert_equal "application/json", last_response.content_type
    get "/nope", {}, { "HTTP_X_REQUESTED_WITH" => "XMLHttpRequest" }
    assert_equal "application/json", last_response.content_type
    get "/nope", {}, { "HTTP_X_REQUESTED_WITH" => "XMLHttpRequest", "HTTP_ACCEPT" => "text/html" }
    assert_equal "text/html; charset=utf-8", last_response.content_type
  end

  def test_wrong_verb_is_405_with_allow_before_auth
    put "/api/bookmarks"
    assert_status 405
    assert_equal "GET, HEAD, POST", last_response.headers["allow"]
    assert_equal({ "message" => "Method Not Allowed" }, json)
    get "/api/bookmarks/1"
    assert_status 405
    assert_equal "DELETE", last_response.headers["allow"]
    post "/up"
    assert_equal "GET, HEAD", last_response.headers["allow"]
  end

  def test_options_lists_methods_without_auth
    options "/api/bookmarks"
    assert_status 200
    assert_equal "GET, HEAD, POST", last_response.headers["allow"]
    assert_equal "", last_response.body
    options "/api/bookmarks/5"
    assert_equal "DELETE", last_response.headers["allow"]
    options "/api/nope"
    assert_status 404
  end

  def test_head_answers_like_get_without_a_body
    head "/up"
    assert_status 200
    assert_equal "", last_response.body
    head "/api/bookmarks"
    assert_status 401
    assert_equal "", last_response.body
    header "Authorization", authed["HTTP_AUTHORIZATION"]
    head "/api/bookmarks"
    assert_status 200
    assert_equal "", last_response.body
  end

  def test_trailing_slashes_are_ignored
    header "Authorization", authed["HTTP_AUTHORIZATION"]
    get "/api/bookmarks/"
    assert_status 200
    get "/api/bookmarks///"
    assert_status 200
    get "/up/"
    assert_status 200
  end

  def test_bad_ids_are_404
    header "Authorization", authed["HTTP_AUTHORIZATION"]
    ["abc", "+5", "-1", "5.0", "0x10", "%205", "99999999999999999999", "9223372036854775808"].each do |id|
      status, = raw("DELETE", "/api/bookmarks/#{id}", headers: authed)
      assert_equal 404, status, id
    end
    assert_equal 404, raw("DELETE", "/api/bookmarks/9223372036854775807", headers: authed).first
  end

  def test_body_over_2_mib_is_413_before_auth
    big = "x" * ((2 * 1024 * 1024) + 1)
    status, _, body = raw("POST", "/api/bookmarks", body: big, headers: { "CONTENT_TYPE" => "application/json" })
    assert_equal 413, status
    assert_equal({ "message" => "The POST data is too large." }, JSON.parse(body))
    status, = raw("POST", "/api/bookmarks", body: big, headers: { "CONTENT_LENGTH" => nil })
    assert_equal 413, status
    status, = raw("POST", "/api/nope", body: big)
    assert_equal 404, status
  end

  def test_invalid_json_is_400_after_auth
    bad = ['{"url":', '{"url": "x",}', "{'url': 1}", "{\"url\": \"\xff\"}", %({"url": "a\tb"}), '{"url": "\ud800"}',
           '{"url": "\udc00"}', '{"url": "x" /* c */}', "[1] // c"]
    bad.each do |body|
      status, = raw("POST", "/api/bookmarks", body:, headers: { "CONTENT_TYPE" => "application/json" })
      assert_equal 401, status
      status, _, out = raw("POST", "/api/bookmarks", body:, headers: authed.merge("CONTENT_TYPE" => "application/json"))
      assert_equal 400, status, body
      assert_equal({ "message" => "The request body is not valid JSON." }, JSON.parse(out))
    end
    status, = raw("POST", "/api/bookmarks", body: '{"url": "https://a.example/x//y", "title": "a/b"}',
                                            headers: authed.merge("CONTENT_TYPE" => "application/json"))
    assert_equal 201, status
  end

  def test_empty_or_non_object_bodies_are_empty_input
    ["", "  \n", "[]", '"https://example.com"', "1", "null"].each do |body|
      status, _, out = raw("POST", "/api/bookmarks", body:, headers: authed.merge("CONTENT_TYPE" => "application/json"))
      assert_equal 422, status, body.inspect
      assert_equal ["The url field is required."], JSON.parse(out)["errors"]["url"]
    end
    status, = raw("POST", "/api/bookmarks", body: "url=https://example.com",
                                            headers: authed.merge("CONTENT_TYPE" => "application/x-www-form-urlencoded"))
    assert_equal 422, status
  end

  def test_malformed_input_is_400
    assert_equal 400, raw("GET", "/api/bookm%ZZarks").first
    assert_equal 400, raw("GET", "/api/bookmarks%00").first
    assert_equal 400, raw("GET", "/api/\xff").first
    assert_equal 401, raw("GET", "/api/bookmarks", query: "tag=%ZZ").first
    ["tag=%ZZ", "tag=%00", "tag=%ff", "%ZZ=1"].each do |query|
      status, _, body = raw("GET", "/api/bookmarks", query:, headers: authed)
      assert_equal 400, status, query
      assert_equal({ "message" => "Bad Request" }, JSON.parse(body))
    end
    status, = raw("POST", "/api/bookmarks", body: '{"url": "https://a.example", "title": "a\u0000b"}',
                                            headers: authed.merge("CONTENT_TYPE" => "application/json"))
    assert_equal 400, status
    assert_equal 400, raw("GET", "/nope%ZZ", headers: { "HTTP_ACCEPT" => "text/html" }).first
  end

  def test_query_parsing
    assert_equal({ "a" => "x;y", "b" => "2", "c" => %w[1 2] }, App::Input.query("a=x;y&b=1&b=+2+&c[]=1&c[]=2&d=&e"))
  end

  def test_unexpected_errors_are_500_without_details
    broken = App.create(TEST_ENV.merge("DATABASE_URL" => "postgres://user:sekret@127.0.0.1:1/nowhere_test"))
    env = Rack::MockRequest.env_for("/api/bookmarks", "HTTP_AUTHORIZATION" => "Bearer 1|#{'a' * 64}")
    log = capture_stderr { @status, @headers, @body = broken.call(env) }
    assert_equal 500, @status
    assert_equal '{"message":"Server Error"}', @body.join
    refute_includes log, "sekret"
    assert_includes log, "ERROR"
  end

  def test_the_app_passes_rack_lint
    linted = Rack::Lint.new(app)
    [["GET", "/up"], ["HEAD", "/up"], ["OPTIONS", "/api/bookmarks"], ["GET", "/nope"], ["GET", "/api/bookmarks"]].each do |method, path|
      status, _, body = linted.call(Rack::MockRequest.env_for(path, method:))
      body.each { nil }
      body.close if body.respond_to?(:close)
      assert_includes [200, 401, 404], status
    end
  end
end
