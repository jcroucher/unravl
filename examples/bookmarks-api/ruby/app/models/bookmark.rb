# frozen_string_literal: true

require "json"

module App
  # bookmarks: id, user_id, url, title (nullable), tags (JSONB list of strings), timestamps.
  class Bookmark < Data.define(:id, :url, :title, :tags, :created_at)
    COLUMNS = "id, url, title, tags, created_at"

    def self.from_row(row)
      tags = JSON.parse(row["tags"])
      raise "bookmarks.tags for id #{row['id']} is not a list of strings" unless tags.is_a?(Array) && tags.all?(String)

      new(id: Integer(row["id"]), url: row["url"], title: row["title"], tags:,
          created_at: Timestamp.json(row["created_at"]))
    end

    # Newest first; id breaks ties within a second. Optional exact tag filter.
    def self.for_user(db, user_id, tag: nil)
      rows = if tag
               db.select("SELECT #{COLUMNS} FROM bookmarks WHERE user_id = $1 AND tags @> $2::jsonb " \
                         "ORDER BY created_at DESC, id DESC", user_id, JSON.generate([tag]))
             else
               db.select("SELECT #{COLUMNS} FROM bookmarks WHERE user_id = $1 ORDER BY created_at DESC, id DESC", user_id)
             end
      rows.map { from_row(_1) }
    end

    def self.create(db, user_id, url:, title:, tags:, now:)
      from_row(db.first("INSERT INTO bookmarks (user_id, url, title, tags, created_at, updated_at) " \
                        "VALUES ($1, $2, $3, $4::jsonb, $5, $5) RETURNING #{COLUMNS}",
                        user_id, url, title, JSON.generate(tags), Timestamp.db(now)))
    end

    # Deletes the user's own bookmark; false when it is missing or someone else's.
    def self.delete_for_user(db, user_id, id)
      !db.first("DELETE FROM bookmarks WHERE id = $1 AND user_id = $2 RETURNING id", id, user_id).nil?
    end

    # The API resource: fields in this order, id first, timestamps last.
    def to_resource = { "id" => id, "url" => url, "title" => title, "tags" => tags, "created_at" => created_at }
  end
end
