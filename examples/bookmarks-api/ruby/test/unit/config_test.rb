# frozen_string_literal: true

require "test_helper"
require "tmpdir"

class ConfigTest < Minitest::Test
  def config(env) = App::Config.from_env({ "APP_ENV" => "testing" }.merge(env))
  def listen(env) = config(env).then { [_1.server_host, _1.server_port] }

  def test_listening_rules
    assert_equal ["127.0.0.1", 8000], listen({})
    assert_equal ["::", 3000], listen({ "PORT" => "3000" })
    %w[1 true TRUE on Yes].each { assert_equal ["::", 8000], listen({ "LARAVEL_CLOUD" => _1 }), _1 }
    %w[0 false no].each { assert_equal ["127.0.0.1", 8000], listen({ "LARAVEL_CLOUD" => _1 }), _1 }
    assert_equal ["::", 4321], listen({ "LARAVEL_CLOUD" => "1", "PORT" => "4321" })
    assert_equal ["::", 8000], listen({ "PORT" => "nope" })
    assert_equal ["::", 8000], listen({ "PORT" => "70000" })
    assert_equal ["0.0.0.0", 9000], listen({ "PORT" => "3000", "SERVER_HOST" => "0.0.0.0", "SERVER_PORT" => "9000" })
    assert_equal ["::", 3000], listen({ "PORT" => "3000", "SERVER_PORT" => "bad" })
  end

  def test_defaults
    c = App::Config.from_env({ "DATABASE_URL" => "postgres://localhost/app" })
    assert c.production?
    refute c.debug
    assert_equal [20, 5, 10, 10], [c.shutdown_timeout, c.db_connect_timeout, c.db_statement_timeout, c.db_max_connections]
  end

  def test_production_needs_a_database_url
    assert_raises(App::ConfigError) { App::Config.from_env({}) }
    assert_equal "postgres://postgres:secret@127.0.0.1:5432/app", config({}).database_url
  end

  def test_malformed_database_url_never_shows_the_password
    ["postgres://user:sekret@host:notaport/db", "postgres://user:sekret@host/db?bogus=1", "mysql://user:sekret@host/db"].each do |url|
      error = assert_raises(App::ConfigError) { App.create(TEST_ENV.merge("DATABASE_URL" => url)) }
      refute_includes error.message, "sekret"
      err = StringIO.new
      assert_equal 1, App::Console.run(["migrate"], env: TEST_ENV.merge("DATABASE_URL" => url), out: StringIO.new, err:)
      refute_includes err.string, "sekret"
    end
  end

  def test_database_url_parsing
    info = App::Database.conninfo(config({ "DATABASE_URL" => "postgres://u:a+b@h:5432/db?sslmode=require" }))
    assert_equal ["a+b", "require", "5", "-c statement_timeout=10000"], info.values_at(:password, :sslmode, :connect_timeout, :options)

    cloud = config({ "LARAVEL_CLOUD" => "1", "DATABASE_URL" => "postgres://u:a+b@h/db?connect_timeout=2&statement_timeout=500" })
    info = App::Database.conninfo(cloud)
    assert_equal ["a b", "2", "-c statement_timeout=500"], info.values_at(:password, :connect_timeout, :options)
  end

  def test_log_redacts_credentials
    assert_equal "failed: postgres://[redacted]@db:5432/x", App::Log.redact("failed: postgres://cloud:pre+flight@db:5432/x")
  end

  def test_env_file_is_read_and_real_variables_win
    Dir.mktmpdir do |dir|
      path = File.join(dir, ".env")
      File.write(path, "# comment\nAPP_ENV=local\nAPP_DEBUG=\"true\"\nPORT='3000'\n\nBROKEN LINE\n")
      env = App::EnvFile.load(path, { "APP_ENV" => "production" })
      assert_equal({ "APP_ENV" => "production", "APP_DEBUG" => "true", "PORT" => "3000" }, env)
    end
    assert_equal({ "A" => "1" }, App::EnvFile.load("/nonexistent/.env", { "A" => "1" }))
  end
end
