# frozen_string_literal: true

module App
  # Logs go to stderr (Laravel Cloud and Docker collect it). Credentials never reach a line:
  # anything shaped like scheme://user:password@ is redacted first.
  module Log
    def self.redact(text) = text.to_s.gsub(%r{([a-z][a-z0-9+.\-]*://)[^\s@/]*@}i, '\1[redacted]@')

    def self.error(message, io: $stderr)
      io.puts "[#{Time.now.utc.strftime('%Y-%m-%d %H:%M:%S')}] ERROR: #{redact(message)}"
    end

    def self.exception(error, io: $stderr)
      trace = (error.backtrace || []).first(5).map { "    #{_1}" }
      error("#{error.class}: #{error.message}\n#{trace.join("\n")}", io:)
    end
  end
end
