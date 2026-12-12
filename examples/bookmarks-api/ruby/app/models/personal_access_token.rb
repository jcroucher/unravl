# frozen_string_literal: true

require "digest"
require "securerandom"
require "rack/utils"

module App
  # Sanctum's shape: shown once as "<id>|<secret>", stored as the sha256 of the secret.
  module PersonalAccessToken
    module_function

    # Returns the plain-text token. It is never stored.
    def issue(db, user, name:, now:)
      secret = SecureRandom.hex(32)
      row = db.first("INSERT INTO personal_access_tokens (user_id, name, token, created_at) " \
                     "VALUES ($1, $2, $3, $4) RETURNING id",
                     user.id, name, Digest::SHA256.hexdigest(secret), Timestamp.db(now))
      "#{row['id']}|#{secret}"
    end

    # The user for a token of the right shape, or nil. Records last_used_at.
    def user_for(db, id, secret, now:)
      row = db.first("SELECT t.token, u.id, u.name, u.email FROM personal_access_tokens t " \
                     "JOIN users u ON u.id = t.user_id WHERE t.id = $1", id)
      return nil unless row && Rack::Utils.secure_compare(row["token"], Digest::SHA256.hexdigest(secret))

      db.execute("UPDATE personal_access_tokens SET last_used_at = $1 WHERE id = $2", Timestamp.db(now), id)
      User.from_row(row)
    end
  end
end
