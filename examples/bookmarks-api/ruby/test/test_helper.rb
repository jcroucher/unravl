# frozen_string_literal: true

require "minitest/autorun"
require "rack/test"
require "json"
require "stringio"
require_relative "../bootstrap/app"

# The test environment never reads the developer's .env.
TEST_ENV = {
  "APP_ENV" => "testing", "APP_DEBUG" => "false",
  "DATABASE_URL" => ENV.fetch("DATABASE_URL", "postgres://postgres:secret@127.0.0.1:5432/app_test")
}.freeze

module TestApp
  def self.app = @app ||= App.create(TEST_ENV)

  # Drops every table and migrates (migrate:fresh), refusing any database not named *_test.
  def self.reset!
    raise "refusing to reset database #{app.db.name.inspect}: not a *_test database" unless app.db.name.end_with?("_test")

    app.migrator(out: StringIO.new).fresh
  end
end

class FeatureTest < Minitest::Test
  include Rack::Test::Methods

  def app = TestApp.app

  def setup
    TestApp.reset!
  end

  def create_user(email = "ann@example.com", name = "Ann")
    App::User.create(app.db, email:, name:, now: Time.now)
  end

  def token_for(user) = App::PersonalAccessToken.issue(app.db, user, name: "test", now: Time.now)

  # actingAs: every following request carries this user's bearer token.
  def acting_as(user)
    header "Authorization", "Bearer #{token_for(user)}"
    user
  end

  def post_json(path, data) = post(path, JSON.generate(data), "CONTENT_TYPE" => "application/json")
  def json = JSON.parse(last_response.body)

  def assert_status(status) = assert_equal(status, last_response.status, last_response.body)

  # Silences (and returns) what the block writes to stderr.
  def capture_stderr
    old = $stderr
    $stderr = StringIO.new
    yield
    $stderr.string
  ensure
    $stderr = old
  end
end
