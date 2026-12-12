# frozen_string_literal: true

module App
  # Verb, path, controller action, middleware: the whole HTTP surface of the app.
  def self.routes(router, bookmarks:, auth:)
    router.get    "/up",                 ->(_) { Http.json(200, { "status" => "up" }) }, bare: true
    router.get    "/api/bookmarks",      bookmarks.method(:index),   middleware: [auth]
    router.post   "/api/bookmarks",      bookmarks.method(:store),   middleware: [auth]
    router.delete "/api/bookmarks/{id}", bookmarks.method(:destroy), middleware: [auth]
    router
  end
end
