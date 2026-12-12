# frozen_string_literal: true

require "json"
require "erb"

module App
  # abort(status): raised anywhere, turned into a response in one place (Kernel).
  class HttpError < StandardError
    MESSAGES = {
      400 => "Bad Request", 401 => "Unauthenticated.", 403 => "Forbidden", 404 => "Not Found",
      405 => "Method Not Allowed", 413 => "The POST data is too large.", 500 => "Server Error"
    }.freeze

    attr_reader :status, :headers

    def initialize(status, message = nil, headers: {})
      @status = status
      @headers = headers
      super(message || MESSAGES.fetch(status, "Error"))
    end
  end

  class ValidationError < StandardError
    attr_reader :errors

    def initialize(errors)
      @errors = errors
      messages = errors.values.flatten
      more = messages.size - 1
      suffix = more.positive? ? " (and #{more} more #{more == 1 ? 'error' : 'errors'})" : ""
      super("#{messages.first}#{suffix}")
    end
  end

  module Http
    BODY_LIMIT = 2 * 1024 * 1024 # 2 MiB, as Laravel Go and Laravel Rust
    SECURITY_HEADERS = { "x-content-type-options" => "nosniff", "x-frame-options" => "SAMEORIGIN" }.freeze

    module_function

    def abort(status, message = nil) = raise(HttpError.new(status, message))

    def json(status, value, headers = {})
      body = JSON.generate(value)
      [status, { "content-type" => "application/json", "content-length" => body.bytesize.to_s }.merge(headers), [body]]
    end

    def no_content = [204, {}, []]

    def html_error(status, message, headers = {})
      title = ERB::Util.h("#{status} #{message}")
      body = "<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\"><title>#{title}</title></head>" \
             "<body><h1>#{status}</h1><p>#{ERB::Util.h(message)}</p></body></html>\n"
      [status, { "content-type" => "text/html; charset=utf-8", "content-length" => body.bytesize.to_s }.merge(headers), [body]]
    end

    # Laravel's expectsJson(): the most preferred Accept type is JSON, or an XHR that accepts
    # anything. Every path under /api/ gets JSON regardless.
    def wants_json?(env, path)
      return true if path.start_with?("/api/")

      best = preferred_type(env["HTTP_ACCEPT"].to_s)
      return true if best && (best.include?("/json") || best.include?("+json"))

      env["HTTP_X_REQUESTED_WITH"] == "XMLHttpRequest" && (best.nil? || best == "*/*" || best == "*")
    end

    def preferred_type(accept)
      types = accept.b.split(",").filter_map do |part|
        type, *params = part.split(";").map(&:strip)
        next if type.nil? || type.empty?

        q = params.filter_map { _1.match(/\Aq\s*=\s*(.*)\z/i)&.[](1) }.first
        [type.downcase, q.nil? ? 1.0 : (q.match?(/\A[0-9]+(\.[0-9]+)?\z/) ? q.to_f : 0.0)]
      end
      types.each_with_index.max_by { |(_, q), i| [q, -i] }&.first&.first
    end

    def bearer_token(env)
      m = env["HTTP_AUTHORIZATION"].to_s.b.match(/\A(\S+) +(.*)\z/m)
      return nil unless m && m[1].casecmp?("bearer")

      token = m[2].strip
      token.empty? || token.match?(/[\s,]/) ? nil : token
    end
  end
end
