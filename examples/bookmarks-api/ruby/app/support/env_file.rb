# frozen_string_literal: true

module App
  # Reads a local .env file: KEY=value lines, # comments, optional surrounding quotes.
  # Real environment variables win, so production needs no .env at all.
  module EnvFile
    def self.load(path, real = ENV)
      values = {}
      if File.file?(path)
        File.foreach(path) do |line|
          next unless (m = line.match(/\A\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*?)\s*\z/))

          value = m[2]
          value = value[1..-2] if value.length >= 2 && value[0] == value[-1] && ["'", '"'].include?(value[0])
          values[m[1]] = value
        end
      end
      values.merge(real.to_h)
    end
  end
end
