require "minitest/autorun"
require "rack/test"
require "tmpdir"
require "json"
require "stringio"
require_relative "../lib/bookmarks/app"
require_relative "../lib/bookmarks/cli"

# Each test gets its own throwaway SQLite file.
class BookmarksTest < Minitest::Test
  def setup
    @dir = Dir.mktmpdir("bookmarks-test")
    @db_path = File.join(@dir, "test.sqlite")
    db = Bookmarks::Database.connect(@db_path)
    Bookmarks::Database.migrate(db)
    db.close
  end

  def teardown
    FileUtils.remove_entry(@dir)
  end

  def with_store
    db = Bookmarks::Database.connect(@db_path)
    yield Bookmarks::Store.new(db)
  ensure
    db&.close
  end

  # Creates a user and returns a token for them.
  def user_with_token(email = "ann@example.com", name = "Ann")
    with_store do |store|
      store.create_user(email: email, name: name) unless store.find_user_by_email(email)
      store.create_token(email)
    end
  end

  def cli(*argv)
    out = StringIO.new
    err = StringIO.new
    status = Bookmarks::CLI.new(out: out, err: err, db_path: @db_path).run(argv)
    [status, out.string, err.string]
  end
end

class ApiTest < BookmarksTest
  include Rack::Test::Methods

  def app
    Bookmarks::App.new(db_path: @db_path)
  end

  def authed(token)
    header "Authorization", "Bearer #{token}"
    header "Accept", "application/json"
  end

  def post_json(path, payload)
    post path, JSON.generate(payload), "CONTENT_TYPE" => "application/json"
  end

  def json_body
    JSON.parse(last_response.body)
  end
end
