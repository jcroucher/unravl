require_relative "test_helper"

class CliTest < BookmarksTest
  def test_user_create
    status, out, = cli("user:create", "ann@example.com", "Ann Smith")
    assert_equal 0, status
    assert_match(/ann@example.com/, out)
    with_store { |s| assert_equal "Ann Smith", s.find_user_by_email("ann@example.com")["name"] }
  end

  def test_user_create_rejects_duplicates_and_bad_input
    cli("user:create", "ann@example.com", "Ann")
    status, _, err = cli("user:create", "ANN@example.com", "Ann again")
    assert_equal 1, status
    assert_match(/already exists/, err)
    assert_equal 1, cli("user:create", "not-an-email", "X")[0]
    assert_equal 2, cli("user:create", "x@example.com")[0]
  end

  def test_token_create_prints_usable_token
    cli("user:create", "ann@example.com", "Ann")
    status, out, = cli("token:create", "ann@example.com")
    assert_equal 0, status
    token = out[/^Token: (\S+)$/, 1]
    refute_nil token
    with_store { |s| assert_equal "ann@example.com", s.user_for_token(token)["email"] }
  end

  def test_tokens_are_stored_hashed
    cli("user:create", "ann@example.com", "Ann")
    token = cli("token:create", "ann@example.com")[1][/^Token: (\S+)$/, 1]
    db = Bookmarks::Database.connect(@db_path)
    stored = db.get_first_value("SELECT token_hash FROM api_tokens")
    db.close
    refute_equal token, stored
  end

  def test_token_create_for_unknown_user_fails
    status, out, err = cli("token:create", "ghost@example.com")
    assert_equal 1, status
    assert_empty out
    assert_match(/No user/, err)
  end

  def test_migrate_fresh_wipes_data
    cli("user:create", "ann@example.com", "Ann")
    assert_equal 0, cli("migrate:fresh", "--force")[0]
    with_store { |s| assert_nil s.find_user_by_email("ann@example.com") }
  end

  def test_migrate_is_idempotent
    assert_equal 0, cli("migrate")[0]
    assert_equal 0, cli("migrate")[0]
  end

  def test_unknown_command
    assert_equal 2, cli("frobnicate")[0]
  end
end
