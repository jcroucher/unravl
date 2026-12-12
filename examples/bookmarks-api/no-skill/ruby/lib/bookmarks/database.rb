require "sqlite3"
require "fileutils"

module Bookmarks
  # Thin wrapper around SQLite: connection setup and schema management.
  module Database
    DEFAULT_PATH = File.expand_path("../../storage/database.sqlite", __dir__)

    SCHEMA = <<~SQL
      CREATE TABLE IF NOT EXISTS users (
        id         INTEGER PRIMARY KEY AUTOINCREMENT,
        email      TEXT NOT NULL UNIQUE COLLATE NOCASE,
        name       TEXT NOT NULL,
        created_at TEXT NOT NULL
      );

      CREATE TABLE IF NOT EXISTS api_tokens (
        id         INTEGER PRIMARY KEY AUTOINCREMENT,
        user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
        token_hash TEXT NOT NULL UNIQUE,
        created_at TEXT NOT NULL
      );

      CREATE TABLE IF NOT EXISTS bookmarks (
        id         INTEGER PRIMARY KEY AUTOINCREMENT,
        user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
        url        TEXT NOT NULL,
        title      TEXT,
        created_at TEXT NOT NULL
      );
      CREATE INDEX IF NOT EXISTS bookmarks_user_created
        ON bookmarks (user_id, created_at DESC, id DESC);

      CREATE TABLE IF NOT EXISTS bookmark_tags (
        bookmark_id INTEGER NOT NULL REFERENCES bookmarks(id) ON DELETE CASCADE,
        position    INTEGER NOT NULL,
        tag         TEXT NOT NULL,
        PRIMARY KEY (bookmark_id, tag)
      );
      CREATE INDEX IF NOT EXISTS bookmark_tags_tag ON bookmark_tags (tag);
    SQL

    TABLES = %w[bookmark_tags bookmarks api_tokens users].freeze

    module_function

    def path
      ENV.fetch("DB_PATH", DEFAULT_PATH)
    end

    def connect(db_path = path)
      FileUtils.mkdir_p(File.dirname(db_path)) unless db_path == ":memory:"
      db = SQLite3::Database.new(db_path, results_as_hash: true)
      db.busy_timeout = 5000
      db.execute("PRAGMA foreign_keys = ON")
      db.execute("PRAGMA journal_mode = WAL") unless db_path == ":memory:"
      db
    end

    def migrate(db)
      db.execute_batch(SCHEMA)
    end

    def fresh(db)
      db.execute("PRAGMA foreign_keys = OFF")
      TABLES.each { |t| db.execute("DROP TABLE IF EXISTS #{t}") }
      db.execute("PRAGMA foreign_keys = ON")
      migrate(db)
    end

    def now
      Time.now.utc.strftime("%Y-%m-%dT%H:%M:%S.%6NZ")
    end
  end
end
