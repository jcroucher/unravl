# frozen_string_literal: true

module App
  class ConfigError < StandardError; end

  # Typed config, read from the environment once at startup. The rest of the app reads this.
  Config = Data.define(
    :env, :debug, :server_host, :server_port, :shutdown_timeout, :laravel_cloud,
    :database_url, :db_connect_timeout, :db_statement_timeout, :db_max_connections
  ) do
    def self.from_env(e)
      cloud = truthy?(e["LARAVEL_CLOUD"])
      host = "127.0.0.1"
      port = 8000
      if present?(e["PORT"]) || cloud # on a host: all interfaces, IPv6 included, and $PORT
        host = "::"
        port = port_number(e["PORT"]) || 8000
      end
      host = e["SERVER_HOST"].strip if present?(e["SERVER_HOST"])
      port = port_number(e["SERVER_PORT"]) || port

      env = present?(e["APP_ENV"]) ? e["APP_ENV"].strip : "production"
      url = e["DATABASE_URL"].to_s.strip
      if url.empty?
        raise ConfigError, "DATABASE_URL is not set." if env == "production"

        url = "postgres://postgres:secret@127.0.0.1:5432/app"
      end

      new(
        env:, debug: truthy?(e["APP_DEBUG"]), server_host: host, server_port: port,
        shutdown_timeout: seconds(e["SERVER_SHUTDOWN_TIMEOUT"], 20), laravel_cloud: cloud,
        database_url: url,
        db_connect_timeout: seconds(e["DB_CONNECT_TIMEOUT"], 5),
        db_statement_timeout: seconds(e["DB_STATEMENT_TIMEOUT"], 10),
        db_max_connections: [seconds(e["DB_MAX_CONNECTIONS"], 10), 1].max
      )
    end

    # As Laravel Go and Laravel Rust read LARAVEL_CLOUD (and APP_DEBUG here): 1, true, on, yes.
    def self.truthy?(value) = %w[1 true on yes].include?(value.to_s.strip.downcase)
    def self.present?(value) = !value.to_s.strip.empty?

    def self.port_number(value)
      v = value.to_s.strip
      n = v.match?(/\A[0-9]{1,5}\z/) ? v.to_i : 0
      n.between?(1, 65_535) ? n : nil
    end

    def self.seconds(value, default)
      v = value.to_s.strip
      v.match?(/\A[0-9]{1,6}\z/) ? v.to_i : default
    end

    def production? = env == "production"
    def inspect = "#<App::Config env=#{env}>" # never print DATABASE_URL
    alias_method :to_s, :inspect
  end
end
