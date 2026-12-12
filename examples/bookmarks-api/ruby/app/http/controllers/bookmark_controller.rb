# frozen_string_literal: true

module App
  class BookmarkController
    STORE_RULES = {
      "url" => [:required, :string, :url, [:max, 2048]],
      "title" => [:string, [:max, 255]],
      "tags" => [:array, [:max, 20]],
      "tags.*" => [:required, :string, [:max, 50]]
    }.freeze
    INDEX_RULES = { "tag" => [:string, [:max, 50]] }.freeze

    def initialize(db, clock)
      @db = db
      @clock = clock
    end

    # GET /api/bookmarks[?tag=x]
    def index(request)
      tag = Validator.validate(request.query, INDEX_RULES)["tag"]
      Http.json(200, { "data" => Bookmark.for_user(@db, request.user.id, tag:).map(&:to_resource) })
    end

    # POST /api/bookmarks
    def store(request)
      input = Validator.validate(request.input, STORE_RULES)
      bookmark = Bookmark.create(@db, request.user.id, url: input["url"], title: input["title"],
                                                       tags: input["tags"] || [], now: @clock.call)
      Http.json(201, { "data" => bookmark.to_resource })
    end

    # DELETE /api/bookmarks/{id}: someone else's bookmark is a 404, like a missing one.
    def destroy(request)
      Http.abort(404) unless Bookmark.delete_for_user(@db, request.user.id, request.params[:id])
      Http.no_content
    end
  end
end
