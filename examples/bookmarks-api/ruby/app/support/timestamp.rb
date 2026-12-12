# frozen_string_literal: true

module App
  # TIMESTAMP(0) columns hold UTC; JSON shows them as Laravel does: 2026-12-09T01:23:01.000000Z.
  module Timestamp
    module_function

    def db(time) = time.utc.strftime("%Y-%m-%d %H:%M:%S")
    def json(value) = value && "#{value.sub(' ', 'T')}.000000Z"
  end
end
