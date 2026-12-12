# frozen_string_literal: true

module App
  # users: id, name, email (stored trimmed and lowercased), created_at, updated_at.
  User = Data.define(:id, :name, :email) do
    def self.normalize_email(email) = email.to_s.strip.downcase

    def self.from_row(row) = new(id: Integer(row["id"]), name: row["name"], email: row["email"])

    # Returns the new user, or nil when the email is taken.
    def self.create(db, email:, name:, now:)
      row = db.first("INSERT INTO users (name, email, created_at, updated_at) VALUES ($1, $2, $3, $3) " \
                     "ON CONFLICT (email) DO NOTHING RETURNING id, name, email",
                     name, normalize_email(email), Timestamp.db(now))
      row && from_row(row)
    end

    def self.find_by_email(db, email)
      row = db.first("SELECT id, name, email FROM users WHERE email = $1", normalize_email(email))
      row && from_row(row)
    end
  end
end
