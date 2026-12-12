# frozen_string_literal: true

require "test_helper"
require "digest"

class AuthTest < FeatureTest
  def setup
    super
    @user = create_user
    @token = token_for(@user)
  end

  def get_with(authorization)
    header "Authorization", authorization
    get "/api/bookmarks"
  end

  def assert_unauthenticated(authorization)
    get_with(authorization)
    assert_equal 401, last_response.status, "expected 401 for #{authorization.inspect}"
    assert_equal({ "message" => "Unauthenticated." }, json)
  end

  def test_every_route_requires_a_token
    get "/api/bookmarks"
    assert_status 401
    assert_equal({ "message" => "Unauthenticated." }, json)
    post_json "/api/bookmarks", { "url" => "https://example.com" }
    assert_status 401
    delete "/api/bookmarks/1"
    assert_status 401
  end

  def test_bad_tokens_are_401
    id, secret = @token.split("|")
    assert_unauthenticated "Basic #{@token}"
    assert_unauthenticated "Bearer"
    assert_unauthenticated "Bearer "
    assert_unauthenticated "Bearer #{secret}"                      # no |
    assert_unauthenticated "Bearer abc|#{secret}"                  # non-numeric id
    assert_unauthenticated "Bearer 99999|#{secret}"                # unknown id
    assert_unauthenticated "Bearer 99999999999999999999|#{secret}" # id beyond 64 bits
    assert_unauthenticated "Bearer #{id}|#{'0' * 64}"              # wrong secret
    assert_unauthenticated "Bearer #{id}|#{secret[0..-2]}"         # wrong length
    assert_unauthenticated "Bearer #{id}|#{secret.upcase}"         # not lowercase hex
    assert_unauthenticated "Bearer #{@token} extra"
    assert_unauthenticated "Bearer #{@token},"
    assert_unauthenticated "Basic x, Bearer #{@token}"
    assert_unauthenticated "Bearer\t#{@token}"
  end

  def test_valid_tokens_are_accepted
    get_with "Bearer #{@token}"
    assert_status 200
    get_with "bearer #{@token}"
    assert_status 200
    get_with "BEARER  #{@token}  "
    assert_status 200
  end

  def test_the_database_holds_the_hash_and_records_last_use
    id, secret = @token.split("|")
    row = app.db.first("SELECT token, last_used_at FROM personal_access_tokens WHERE id = $1", id.to_i)
    assert_equal Digest::SHA256.hexdigest(secret), row["token"]
    assert_nil row["last_used_at"]
    refute_includes app.db.select("SELECT token FROM personal_access_tokens").map { _1["token"] }, secret

    get_with "Bearer #{@token}"
    refute_nil app.db.first("SELECT last_used_at FROM personal_access_tokens WHERE id = $1", id.to_i)["last_used_at"]
  end

  def test_a_deleted_user_s_token_is_401
    app.db.execute("DELETE FROM users WHERE id = $1", @user.id)
    assert_unauthenticated "Bearer #{@token}"
  end
end
