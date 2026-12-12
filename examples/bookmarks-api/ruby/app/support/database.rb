# frozen_string_literal: true

require "pg"
require "uri"

module App
  # One configured Postgres connection pool, from DATABASE_URL. Connects lazily (on the first
  # query), honours sslmode, gives up connecting after DB_CONNECT_TIMEOUT and on each statement
  # after DB_STATEMENT_TIMEOUT. Queries are parameterised ($1, $2...), never built from input.
  class Database
    class Error < StandardError; end

    attr_reader :name

    def initialize(config)
      @conninfo = self.class.conninfo(config)
      @name = @conninfo[:dbname].to_s
      @wait = config.db_connect_timeout + config.db_statement_timeout
      @slots = Thread::Queue.new
      config.db_max_connections.times { @slots << :empty }
    end

    # Parses DATABASE_URL with libpq's own parser. On Laravel Cloud a "+" in the user or password
    # means a space. A connect_timeout or statement_timeout in the URL wins over the defaults.
    def self.conninfo(config)
      url = config.database_url
      raise ArgumentError unless url.match?(%r{\Apostgres(?:ql)?://}i)

      url = url.sub(%r{\A([a-z]+://)([^@/?#]*)@}i) { "#{$1}#{$2.gsub('+', '%20')}@" } if config.laravel_cloud
      base, query = url.split("?", 2)
      params = URI.decode_www_form(query.to_s)
      statement = params.to_h["statement_timeout"]
      query = URI.encode_www_form(params.reject { |k, _| k == "statement_timeout" })
      info = PG::Connection.conninfo_parse(query.empty? ? base : "#{base}?#{query}")
                           .each_with_object({}) { |o, h| h[o[:keyword].to_sym] = o[:val] if o[:val] }
      raise ArgumentError if info[:port] && !info[:port].match?(/\A[0-9]+(?:,[0-9]+)*\z/)

      info[:connect_timeout] ||= config.db_connect_timeout.to_s
      unless info[:options].to_s.include?("statement_timeout")
        info[:options] = "#{info[:options]} -c statement_timeout=#{statement || (config.db_statement_timeout * 1000)}".strip
      end
      info
    rescue ArgumentError, PG::Error
      raise ConfigError, "DATABASE_URL is not a valid Postgres URL."
    end

    # A dedicated connection, outside the pool (the migrator's advisory lock needs one).
    def connect = PG::Connection.new(@conninfo)

    def select(sql, *params) = with_connection { _1.exec_params(sql, params).to_a }
    def first(sql, *params) = select(sql, *params).first
    def execute(sql, *params) = with_connection { _1.exec_params(sql, params).cmd_tuples }

    def with_connection
      slot = @slots.pop(timeout: @wait) or raise Error, "Timed out waiting for a database connection."
      conn = slot == :empty ? nil : slot
      reusable = false
      begin
        conn ||= connect
        result = yield conn
        reusable = conn.status == PG::CONNECTION_OK && conn.transaction_status == PG::PQTRANS_IDLE
        result
      ensure
        # A connection interrupted mid-query (an error, a request deadline) is never reused.
        unless reusable
          begin
            conn&.close
          rescue StandardError
            nil
          end
        end
        @slots << (reusable ? conn : :empty)
      end
    end
  end
end
