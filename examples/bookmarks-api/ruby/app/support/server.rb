# frozen_string_literal: true

require "puma"
require "puma/configuration"
require "puma/launcher"

module App
  # Puma in single mode, one thread per pooled database connection. SIGTERM stops accepting,
  # finishes in-flight requests and exits within SERVER_SHUTDOWN_TIMEOUT.
  module Server
    def self.run(app)
      config = app.config
      host = config.server_host.include?(":") ? "[#{config.server_host}]" : config.server_host
      puma = Puma::Configuration.new do |c|
        c.bind "tcp://#{host}:#{config.server_port}"
        c.workers 0 # Puma would read WEB_CONCURRENCY otherwise
        c.threads 0, config.db_max_connections
        c.http_content_length_limit 2 * Http::BODY_LIMIT # the app answers 413 below this
        c.force_shutdown_after config.shutdown_timeout
        c.environment config.env
        c.log_requests false
        c.app app
      end
      Puma::Launcher.new(puma, log_writer: Puma::LogWriter.stdio).run
      0
    end
  end
end
