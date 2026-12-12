# frozen_string_literal: true

require "json"
require "uri"

module App
  # Reading request input: the path, the query string and a JSON body. Malformed input
  # (bad percent-encoding, invalid UTF-8, NUL) is a 400 "Bad Request"; a body that isn't valid
  # JSON is a 400 with Go's message. Strings are trimmed and empty ones become null
  # (Laravel's TrimStrings + ConvertEmptyStringsToNull).
  module Input
    INVALID_JSON = "The request body is not valid JSON."
    TRIM = /\A[[:space:]\u{FEFF}\u{200B}\u{200E}]+|[[:space:]\u{FEFF}\u{200B}\u{200E}]+\z/

    module_function

    def path(raw)
      clean(URI.decode_uri_component(raw.to_s))
    rescue ArgumentError
      Http.abort(400)
    end

    # Only & separates; the last of a repeated key wins; name[]=x makes a list; empty is absent.
    def query(raw)
      params = {}
      raw.to_s.split("&", -1).each do |pair|
        next if pair.empty?

        key, value = pair.split("=", 2).map { decode(_1.to_s) }
        value = normalize(value)
        if key.end_with?("[]")
          key = key.delete_suffix("[]")
          params[key] = params[key].is_a?(Array) ? params[key] : []
          params[key] << value
        elsif value.nil?
          params.delete(key)
        else
          params[key] = value
        end
      end
      params
    end

    # A JSON object becomes the input; any other JSON value, an empty body or a body that isn't
    # JSON (by Content-Type) is empty input.
    def body(raw, content_type)
      return {} unless content_type.to_s.downcase.include?("json")

      text = raw.to_s.dup.force_encoding(Encoding::UTF_8)
      raise HttpError.new(400, INVALID_JSON) unless text.valid_encoding?
      return {} if text.match?(/\A[ \t\r\n]*\z/)

      data = begin
        JSON.parse(text)
      rescue JSON::ParserError
        raise HttpError.new(400, INVALID_JSON)
      end
      # Ruby's json accepts comments; strict JSON has none. Outside strings, valid JSON has no "/".
      raise HttpError.new(400, INVALID_JSON) if text.gsub(/"(?:[^"\\]|\\.)*"/m, "").include?("/")

      data.is_a?(Hash) ? normalize(data) : {}
    end

    def decode(text)
      clean(URI.decode_www_form_component(text))
    rescue ArgumentError
      Http.abort(400)
    end

    def clean(text)
      text = text.dup.force_encoding(Encoding::UTF_8)
      Http.abort(400) unless text.valid_encoding? && !text.include?("\0")
      text
    end

    def normalize(value)
      case value
      when Hash then value.to_h { |k, v| [check(k), normalize(v)] }
      when Array then value.map { normalize(_1) }
      when String
        v = check(value).gsub(TRIM, "")
        v.empty? ? nil : v
      else value
      end
    end

    # The source was valid UTF-8, so an invalid string here came from a lone surrogate escape
    # (invalid JSON); a NUL is malformed input.
    def check(text)
      raise HttpError.new(400, INVALID_JSON) unless text.valid_encoding?
      Http.abort(400) if text.include?("\0")
      text
    end
  end
end
