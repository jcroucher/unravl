require "securerandom"
require "digest"
require_relative "database"

module Bookmarks
  class Error < StandardError; end

  # All data access goes through here. Every bookmark query is scoped by
  # user_id so one user can never read or delete another user's rows.
  class Store
    def initialize(db)
      @db = db
    end

    # --- users & tokens -----------------------------------------------------

    def create_user(email:, name:)
      email = email.to_s.strip
      name = name.to_s.strip
      raise Error, "Invalid email address: #{email.inspect}" unless email.match?(/\A[^@\s]+@[^@\s]+\z/)
      raise Error, "Name must not be empty" if name.empty?
      raise Error, "A user with email #{email} already exists" if find_user_by_email(email)

      @db.execute("INSERT INTO users (email, name, created_at) VALUES (?, ?, ?)", [email, name, Database.now])
      find_user_by_email(email)
    end

    def find_user_by_email(email)
      @db.get_first_row("SELECT * FROM users WHERE email = ?", [email.to_s.strip])
    end

    # Returns the plaintext token. Only a SHA-256 hash is stored, so the
    # plaintext cannot be recovered later.
    def create_token(email)
      user = find_user_by_email(email) or raise Error, "No user with email #{email}"
      token = SecureRandom.hex(32)
      @db.execute("INSERT INTO api_tokens (user_id, token_hash, created_at) VALUES (?, ?, ?)",
                  [user["id"], self.class.hash_token(token), Database.now])
      token
    end

    def user_for_token(token)
      return nil if token.nil? || token.empty?

      @db.get_first_row(<<~SQL, [self.class.hash_token(token)])
        SELECT users.* FROM api_tokens JOIN users ON users.id = api_tokens.user_id
        WHERE api_tokens.token_hash = ?
      SQL
    end

    def self.hash_token(token)
      Digest::SHA256.hexdigest(token)
    end

    # --- bookmarks ----------------------------------------------------------

    def list_bookmarks(user_id, tag: nil)
      sql = +"SELECT b.* FROM bookmarks b WHERE b.user_id = ?"
      params = [user_id]
      if tag
        sql << " AND EXISTS (SELECT 1 FROM bookmark_tags t WHERE t.bookmark_id = b.id AND t.tag = ?)"
        params << tag
      end
      sql << " ORDER BY b.created_at DESC, b.id DESC"
      rows = @db.execute(sql, params)
      tags = tags_for(rows.map { |r| r["id"] })
      rows.map { |r| serialize(r, tags.fetch(r["id"], [])) }
    end

    def create_bookmark(user_id, url:, title:, tags:)
      @db.transaction do
        @db.execute("INSERT INTO bookmarks (user_id, url, title, created_at) VALUES (?, ?, ?, ?)",
                    [user_id, url, title, Database.now])
        id = @db.last_insert_row_id
        tags.each_with_index do |tag, i|
          @db.execute("INSERT INTO bookmark_tags (bookmark_id, position, tag) VALUES (?, ?, ?)", [id, i, tag])
        end
        row = @db.get_first_row("SELECT * FROM bookmarks WHERE id = ?", [id])
        serialize(row, tags)
      end
    end

    # Returns true if a bookmark owned by this user was deleted.
    def delete_bookmark(user_id, id)
      @db.execute("DELETE FROM bookmarks WHERE id = ? AND user_id = ?", [id, user_id])
      @db.changes.positive?
    end

    private

    def tags_for(ids)
      return {} if ids.empty?

      placeholders = (["?"] * ids.size).join(",")
      @db.execute("SELECT bookmark_id, tag FROM bookmark_tags WHERE bookmark_id IN (#{placeholders}) " \
                  "ORDER BY bookmark_id, position", ids)
         .each_with_object(Hash.new { |h, k| h[k] = [] }) { |r, acc| acc[r["bookmark_id"]] << r["tag"] }
    end

    def serialize(row, tags)
      {
        "id" => row["id"],
        "url" => row["url"],
        "title" => row["title"],
        "tags" => tags,
        "created_at" => row["created_at"]
      }
    end
  end
end
