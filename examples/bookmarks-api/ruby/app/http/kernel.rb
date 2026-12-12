# frozen_string_literal: true

require "timeout"

module App
  Request = Struct.new(:env, :path, :params, :query, :input, :user)

  # The HTTP kernel, in the order the skill fixes: route match (404, 405, OPTIONS) -> body size
  # (413) -> route middleware (401) -> reading the input (400) -> the action (422, ...).
  # Every error becomes a response here, in JSON or HTML as the request prefers.
  class Kernel
    DEADLINE = 25 # seconds; a request never hangs on the database (database.md: within 30)

    def initialize(router, config)
      @router = router
      @config = config
    end

    def call(env)
      path = env["PATH_INFO"].to_s.b
      status, headers, body = begin
        path = Input.path(path)
        dispatch(env, path)
      rescue HttpError => e
        error(env, path, e.status, e.message, e.headers)
      rescue ValidationError => e
        Http.json(422, { "message" => e.message, "errors" => e.errors })
      rescue StandardError, Timeout::Error => e
        Log.exception(e)
        error(env, path, 500, @config.debug ? Log.redact(e.message) : "Server Error")
      end
      [status, headers.merge(Http::SECURITY_HEADERS), body]
    end

    private

    def dispatch(env, path)
      match = @router.match(env["REQUEST_METHOD"], path)
      return [200, { "allow" => match.allow }, []] if match.is_a?(Router::Options)

      route = match.route
      request = Request.new(env, path, match.params, {}, {}, nil)
      return route.action.call(request) if route.bare

      raw = read_body(env)
      action = lambda do |req|
        req.query = Input.query(env["QUERY_STRING"])
        req.input = Input.body(raw, env["CONTENT_TYPE"])
        route.action.call(req)
      end
      pipeline = route.middleware.reverse.reduce(action) { |nxt, mw| ->(req) { mw.call(req, nxt) } }
      Timeout.timeout(DEADLINE) { pipeline.call(request) }
    end

    def read_body(env)
      Http.abort(413) if env["CONTENT_LENGTH"].to_s.match?(/\A[0-9]+\z/) && env["CONTENT_LENGTH"].to_i > Http::BODY_LIMIT
      input = env["rack.input"] or return ""
      raw = input.read(Http::BODY_LIMIT + 1).to_s
      Http.abort(413) if raw.bytesize > Http::BODY_LIMIT
      raw
    end

    def error(env, path, status, message, headers = {})
      return Http.json(status, { "message" => message }, headers) if Http.wants_json?(env, path)

      Http.html_error(status, message, headers)
    end
  end
end
