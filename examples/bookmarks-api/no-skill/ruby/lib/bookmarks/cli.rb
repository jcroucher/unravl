require_relative "database"
require_relative "store"

module Bookmarks
  # Admin commands, invoked as `./run artisan <command> [args]`.
  class CLI
    USAGE = <<~TXT
      Usage: ./run artisan <command> [args]

        migrate                      Create tables that don't exist yet
        migrate:fresh [--force]      Drop all tables and recreate the schema
        user:create <email> <name>   Create a user
        token:create <email>         Create an API token for a user (printed once)
    TXT

    def initialize(out: $stdout, err: $stderr, db_path: Database.path)
      @out = out
      @err = err
      @db_path = db_path
    end

    # Returns a process exit status.
    def run(argv)
      command, *args = argv
      case command
      when "migrate"
        with_db { |db| Database.migrate(db) }
        @out.puts "Migrated."
      when "migrate:fresh"
        with_db { |db| Database.fresh(db) }
        @out.puts "Dropped all tables and re-migrated."
      when "user:create"
        email, *name = args
        return usage_error("user:create needs <email> <name>") if email.nil? || name.empty?

        user = with_db { |db| Store.new(db).create_user(email: email, name: name.join(" ")) }
        @out.puts "Created user ##{user['id']} #{user['email']} (#{user['name']})."
      when "token:create"
        return usage_error("token:create needs <email>") unless args.size == 1

        token = with_db { |db| Store.new(db).create_token(args[0]) }
        @out.puts "Token: #{token}"
      when nil, "help", "--help", "-h"
        @out.puts USAGE
      else
        return usage_error("Unknown command: #{command}")
      end
      0
    rescue Error => e
      @err.puts "Error: #{e.message}"
      1
    end

    private

    def with_db
      db = Database.connect(@db_path)
      Database.migrate(db)
      yield db
    ensure
      db&.close
    end

    def usage_error(message)
      @err.puts "Error: #{message}"
      @err.puts USAGE
      2
    end
  end
end
