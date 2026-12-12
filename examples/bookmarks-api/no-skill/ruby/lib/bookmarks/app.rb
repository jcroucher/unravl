require "json"
require "rack"
require_relative "database"
require_relative "store"
require_relative "validator"

module Bookmarks
  # The HTTP API as a plain Rack application.
  class App
    MAX_BODY = 64 * 1024

    # Raised while handling a request to short-circuit with an error response.
    class Halt < StandardError
      attr_reader :response

      def initialize(response)
        super("halt")
        @response = response
      end
    end
    JSON_HEADERS = { "content-type" => "application/json" }.freeze

    def initialize(db_path: Database.path)
      @db_path = db_path
    end

    def call(env)
      req = Rack::Request.new(env)
      route(req)
    rescue Halt => e
      e.response
    rescue StandardError => e
      warn "#{e.class}: #{e.message}\n#{e.backtrace&.first(10)&.join("\n")}"
      json(500, "message" => "Server Error")
    end

    private

    def route(req)
      path = req.path_info.chomp("/")
      case path
      when "/api/bookmarks"
        case req.request_method
        when "GET" then with_user(req) { |store, user| index(req, store, user) }
        when "POST" then with_user(req) { |store, user| create(req, store, user) }
        else method_not_allowed("GET, POST")
        end
      when %r{\A/api/bookmarks/([^/]+)\z}
        id = Regexp.last_match(1)
        if req.request_method == "DELETE"
          with_user(req) { |store, user| destroy(id, store, user) }
        else
          method_not_allowed("DELETE")
        end
      else
        json(404, "message" => "Not Found")
      end
    end

    def index(req, store, user)
      tag = req.GET["tag"]
      tag = tag.is_a?(String) && !tag.strip.empty? ? tag.strip : nil
      json(200, "data" => store.list_bookmarks(user["id"], tag: tag))
    end

    def create(req, store, user)
      body = read_body(req)
      attrs, errors = Validator.bookmark(body)
      return json(422, "message" => errors.values.flatten.first, "errors" => errors) unless attrs

      json(201, "data" => store.create_bookmark(user["id"], **attrs))
    end

    def destroy(id, store, user)
      # Someone else's bookmark is reported exactly like a missing one, so
      # ids belonging to other users are not disclosed.
      if id.match?(/\A\d{1,18}\z/) && store.delete_bookmark(user["id"], id.to_i)
        [204, {}, []]
      else
        json(404, "message" => "Bookmark not found.")
      end
    end

    def with_user(req)
      db = Database.connect(@db_path)
      store = Store.new(db)
      user = store.user_for_token(bearer_token(req))
      return json(401, "message" => "Unauthenticated.") unless user

      yield store, user
    ensure
      db&.close
    end

    def bearer_token(req)
      header = req.get_header("HTTP_AUTHORIZATION").to_s
      match = header.match(/\ABearer\s+(\S+)\s*\z/i)
      match && match[1]
    end

    def read_body(req)
      raw = req.body ? req.body.read(MAX_BODY + 1).to_s : ""
      halt(413, "Request body too large.") if raw.bytesize > MAX_BODY

      media_type = req.media_type.to_s
      if media_type == "application/x-www-form-urlencoded" || media_type == "multipart/form-data"
        halt(415, "Send the request body as JSON (Content-Type: application/json).")
      end
      return {} if raw.strip.empty?

      JSON.parse(raw)
    rescue JSON::ParserError
      halt(400, "The request body is not valid JSON.")
    end

    def halt(status, message)
      raise Halt, json(status, "message" => message)
    end

    def method_not_allowed(allowed)
      status, headers, body = json(405, "message" => "Method Not Allowed")
      [status, headers.merge("allow" => allowed), body]
    end

    def json(status, payload)
      [status, JSON_HEADERS.dup, [JSON.generate(payload)]]
    end
  end
end
