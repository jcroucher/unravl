# frozen_string_literal: true

module App
  # artisan: `bundle exec ./artisan <command> [args] [--force]`. Errors go to stderr, exit 1.
  class Console
    PROGRAM = "bundle exec ./artisan"
    COMMANDS = {
      "list" => "List commands",
      "serve" => "Serve the application (127.0.0.1:8000; [::]:$PORT on a host)",
      "migrate" => "Run the database migrations",
      "migrate:fresh" => "Drop all tables and re-run all migrations",
      "migrate:rollback" => "Roll back the last batch of migrations",
      "user:create" => "Create a user: user:create <email> <name>",
      "token:create" => "Create an API token: token:create <email> [name]"
    }.freeze
    MIGRATIONS = { "migrate" => :migrate, "migrate:fresh" => :fresh, "migrate:rollback" => :rollback }.freeze

    def self.run(argv, env: App.environment, out: $stdout, err: $stderr)
      new(env, out, err).run(argv)
    end

    def initialize(env, out, err)
      @env = env
      @out = out
      @err = err
    end

    def run(argv)
      positional = argv.reject { _1.start_with?("--") }
      name = positional.first || "list"
      force = argv.include?("--force")
      args = positional.drop(1)
      return fail!("Command \"#{name}\" is not defined.") unless COMMANDS.key?(name)
      return list if name == "list"

      app = App.create(@env)
      case name
      when "serve" then Server.run(app)
      when *MIGRATIONS.keys then migrate(app, MIGRATIONS[name], force)
      when "user:create" then user_create(app, args)
      when "token:create" then token_create(app, args)
      end
    rescue ConfigError, Database::Error, PG::Error => e
      fail!(e.message)
    rescue StandardError => e
      Log.exception(e, io: @err)
      1
    end

    private

    def list
      @out.puts "Available commands:"
      COMMANDS.each { |cmd, text| @out.puts format("  %-18s %s", cmd, text) }
      0
    end

    def migrate(app, action, force)
      return fail!("Application in production. Use --force to run.") if app.config.production? && !force

      app.migrator(out: @out).public_send(action)
      0
    end

    def user_create(app, args)
      return usage("user:create <email> <name>") unless args.size == 2

      email = User.normalize_email(args[0])
      name = args[1].strip
      return fail!("The email field must be a valid email address.") unless email.match?(/\A[^@\s]+@[^@\s]+\z/)
      return fail!("The name field is required.") if name.empty?
      return fail!("The name field must not be greater than 255 characters.") if name.length > 255

      user = User.create(app.db, email:, name:, now: app.now) or return fail!("The email has already been taken.")
      @out.puts "User created: #{user.email} (id #{user.id})"
      0
    end

    def token_create(app, args)
      return usage("token:create <email> [name]") unless args.size.between?(1, 2)

      user = User.find_by_email(app.db, args[0]) or return fail!("No user with email #{User.normalize_email(args[0])}.")
      token = PersonalAccessToken.issue(app.db, user, name: args[1].to_s.strip.empty? ? "cli" : args[1].strip, now: app.now)
      @out.puts "Token: #{token}"
      @out.puts "Store it now: it won't be shown again."
      0
    end

    def usage(line) = fail!("Usage: #{PROGRAM} #{line}")

    def fail!(message)
      @err.puts Log.redact(message)
      1
    end
  end
end
