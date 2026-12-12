# frozen_string_literal: true

module App
  # Bearer-token guard: resolves the user or answers 401 {"message": "Unauthenticated."}.
  # The token's shape is checked before any query, so a bad token never touches the database.
  class Authenticate
    TOKEN = /\A([0-9]+)\|([0-9a-f]{64})\z/

    def initialize(db, clock)
      @db = db
      @clock = clock
    end

    def call(request, nxt)
      m = TOKEN.match(Http.bearer_token(request.env).to_s)
      Http.abort(401) unless m && Integer(m[1], 10) <= Router::INT64_MAX

      request.user = PersonalAccessToken.user_for(@db, Integer(m[1], 10), m[2], now: @clock.call) || Http.abort(401)
      nxt.call(request)
    end
  end
end
