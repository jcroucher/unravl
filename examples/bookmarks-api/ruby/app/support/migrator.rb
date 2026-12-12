# frozen_string_literal: true

module App
  # Laravel's migrator: timestamped SQL files with "-- up" and "-- down" sections, run once each
  # in name order, recorded in `migrations` in batches. All work happens on one dedicated
  # connection holding a Postgres advisory lock, so two deploys never migrate at once.
  class Migrator
    LOCK = 7_302_115_001 # any constant; identifies this app's migration lock

    def initialize(db, dir, out: $stdout)
      @db = db
      @dir = dir
      @out = out
    end

    def migrate
      locked do |conn|
        ran = conn.exec("SELECT migration FROM migrations").column_values(0)
        pending = files.keys.reject { ran.include?(_1) }
        next @out.puts("Nothing to migrate.") if pending.empty?

        batch = conn.exec("SELECT COALESCE(MAX(batch), 0) + 1 FROM migrations").getvalue(0, 0).to_i
        pending.each do |name|
          conn.transaction do
            conn.exec(section(name, "up"))
            conn.exec_params("INSERT INTO migrations (migration, batch) VALUES ($1, $2)", [name, batch])
          end
          @out.puts "Migrated: #{name}"
        end
      end
    end

    def rollback
      locked do |conn|
        last = conn.exec("SELECT migration FROM migrations WHERE batch = (SELECT MAX(batch) FROM migrations) " \
                         "ORDER BY migration DESC").column_values(0)
        next @out.puts("Nothing to rollback.") if last.empty?

        last.each do |name|
          conn.transaction do
            conn.exec(section(name, "down"))
            conn.exec_params("DELETE FROM migrations WHERE migration = $1", [name])
          end
          @out.puts "Rolled back: #{name}"
        end
      end
    end

    # Drops every table in the current schema (not the schema: a hosted user may not own it).
    def fresh
      locked do |conn|
        conn.exec("SELECT tablename FROM pg_tables WHERE schemaname = current_schema()").column_values(0).each do |t|
          conn.exec("DROP TABLE IF EXISTS #{conn.quote_ident(t)} CASCADE")
        end
        @out.puts "Dropped all tables."
      end
      migrate
    end

    private

    def files
      Dir[File.join(@dir, "*.sql")].sort.to_h { [File.basename(_1, ".sql"), _1] }
    end

    def section(name, which)
      path = files.fetch(name) { raise "Migration file not found: #{name}" }
      parts = File.read(path).split(/^--\s*(up|down)\s*$/i)
      parts.drop(1).each_slice(2).to_h { |(k, sql)| [k.downcase, sql.to_s] }.fetch(which, "").then do |sql|
        sql.strip.empty? ? "SELECT 1" : sql
      end
    end

    # Waiting for the lock is exempt from statement_timeout; the previous value is restored after.
    def locked
      conn = @db.connect
      conn.set_notice_processor { nil } # "relation migrations already exists, skipping"
      previous = conn.exec("SHOW statement_timeout").getvalue(0, 0)
      conn.exec("SET statement_timeout = 0")
      conn.exec_params("SELECT pg_advisory_lock($1)", [LOCK])
      conn.exec_params("SELECT set_config('statement_timeout', $1, false)", [previous])
      conn.exec("CREATE TABLE IF NOT EXISTS migrations " \
                "(id SERIAL PRIMARY KEY, migration TEXT NOT NULL UNIQUE, batch INTEGER NOT NULL)")
      yield conn
    ensure
      begin
        conn&.exec_params("SELECT pg_advisory_unlock($1)", [LOCK])
      rescue PG::Error
        nil
      end
      conn&.close
    end
  end
end
