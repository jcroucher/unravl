# frozen_string_literal: true

module App
  # Verb + path -> action, matched in order. {id} is ASCII digits that fit a signed 64-bit
  # integer (Laravel's whereNumber()); anything else doesn't match, so it is a 404.
  class Router
    Route = Data.define(:method, :regex, :params, :action, :middleware, :bare)
    Match = Data.define(:route, :params)
    Options = Data.define(:allow)
    INT64_MAX = (2**63) - 1

    def initialize
      @routes = []
    end

    def get(path, action, **opts) = add("GET", path, action, **opts)
    def post(path, action, **opts) = add("POST", path, action, **opts)
    def delete(path, action, **opts) = add("DELETE", path, action, **opts)

    # Returns a Match, or Options (OPTIONS on a known path), or raises 404 / 405 (with Allow).
    def match(method, path)
      path = path.sub(%r{(?<=.)/+\z}, "") # trailing slashes are ignored, however many
      candidates = @routes.filter_map do |route|
        m = route.regex.match(path) or next
        values = m.captures
        next unless values.all? { Integer(_1, 10) <= INT64_MAX }

        [route, route.params.zip(values.map { Integer(_1, 10) }).to_h]
      end
      raise HttpError.new(404) if candidates.empty?

      found = candidates.find { |route, _| route.method == method || (method == "HEAD" && route.method == "GET") }
      return Match.new(*found) if found

      methods = candidates.map { _1.first.method }
      methods << "HEAD" if methods.include?("GET")
      allow = methods.uniq.sort.join(", ")
      return Options.new(allow) if method == "OPTIONS"

      raise HttpError.new(405, headers: { "allow" => allow })
    end

    private

    def add(method, path, action, middleware: [], bare: false)
      params = path.scan(/\{(\w+)\}/).flatten.map(&:to_sym)
      regex = Regexp.new("\\A#{Regexp.escape(path).gsub(/\\\{\w+\\\}/, '([0-9]+)')}\\z")
      @routes << Route.new(method:, regex:, params:, action:, middleware:, bare:)
    end
  end
end
