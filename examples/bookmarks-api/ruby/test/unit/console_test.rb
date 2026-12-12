# frozen_string_literal: true

require "test_helper"

class ConsoleTest < FeatureTest
  def artisan(*argv, env: TEST_ENV)
    @out = StringIO.new
    @err = StringIO.new
    App::Console.run(argv, env:, out: @out, err: @err)
  end

  def test_list
    assert_equal 0, artisan("list")
    assert_includes @out.string, "user:create"
  end

  def test_unknown_command
    assert_equal 1, artisan("nope")
    assert_includes @err.string, 'Command "nope" is not defined.'
  end

  def test_user_create_stores_a_normalised_email
    assert_equal 0, artisan("user:create", "  Ann@Example.COM ", "Ann")
    assert_includes @out.string, "ann@example.com"
    assert_equal "ann@example.com", App::User.find_by_email(app.db, "ANN@example.com ").email

    assert_equal 1, artisan("user:create", "ann@EXAMPLE.com", "Ann Again")
    assert_includes @err.string, "The email has already been taken."
  end

  def test_user_create_checks_its_arguments
    assert_equal 1, artisan("user:create", "ann@example.com")
    assert_equal "Usage: bundle exec ./artisan user:create <email> <name>\n", @err.string
    assert_equal 1, artisan("user:create", "not-an-email", "Ann")
    assert_includes @err.string, "valid email address"
    assert_equal 1, artisan("user:create", "a@b.c", " ")
    assert_includes @err.string, "The name field is required."
  end

  def test_token_create_prints_the_token_once
    create_user
    assert_equal 0, artisan("token:create", "ANN@example.com")
    token = @out.string[/^Token: (\d+\|[0-9a-f]{64})$/, 1]
    refute_nil token
    assert_equal "cli", app.db.first("SELECT name FROM personal_access_tokens")["name"]

    header "Authorization", "Bearer #{token}"
    get "/api/bookmarks"
    assert_equal 200, last_response.status

    assert_equal 0, artisan("token:create", "ann@example.com", "laptop")
    assert_equal 1, artisan("token:create", "bob@example.com")
    assert_includes @err.string, "No user"
    assert_equal 1, artisan("token:create")
    assert_includes @err.string, "Usage: bundle exec ./artisan token:create <email> [name]"
  end

  def test_production_refuses_to_migrate_without_force
    production = TEST_ENV.merge("APP_ENV" => "production")
    %w[migrate migrate:fresh migrate:rollback].each do |command|
      assert_equal 1, artisan(command, env: production)
      assert_includes @err.string, "Application in production. Use --force to run."
    end
    assert_equal 0, artisan("migrate", "--force", env: production)
    assert_equal "Nothing to migrate.\n", @out.string
    assert_equal 0, artisan("--force", "migrate", env: production)
  end

  def test_migrate_rollback_and_migrate_again
    tables = -> { app.db.select("SELECT tablename FROM pg_tables WHERE schemaname = current_schema()").map { _1["tablename"] }.sort }
    assert_equal %w[bookmarks migrations personal_access_tokens users], tables.call

    assert_equal 0, artisan("migrate:rollback")
    assert_equal 3, @out.string.scan("Rolled back:").size
    assert_equal %w[migrations], tables.call
    assert_equal 0, artisan("migrate:rollback")
    assert_equal "Nothing to rollback.\n", @out.string

    assert_equal 0, artisan("migrate")
    assert_equal 3, @out.string.scan("Migrated:").size
    assert_equal 0, artisan("migrate")
    assert_equal "Nothing to migrate.\n", @out.string
  end

  def test_two_migrators_at_once_run_each_migration_once
    app.db.execute("DROP TABLE bookmarks, personal_access_tokens, users, migrations")
    outs = Array.new(2) { StringIO.new }
    outs.map { |out| Thread.new { app.migrator(out:).migrate } }.each(&:join)
    assert_equal 3, outs.sum { _1.string.scan("Migrated:").size }
    assert_equal [1], app.db.select("SELECT DISTINCT batch FROM migrations").map { _1["batch"].to_i }
  end
end
