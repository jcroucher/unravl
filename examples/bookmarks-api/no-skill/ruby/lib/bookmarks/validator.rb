require "uri"

module Bookmarks
  # Validates and normalises a POST /api/bookmarks payload.
  # Returns [attributes, errors]; errors is a Hash of field => [messages].
  module Validator
    MAX_URL = 2048
    MAX_TITLE = 255
    MAX_TAG = 50
    MAX_TAGS = 20

    module_function

    def bookmark(input)
      errors = Hash.new { |h, k| h[k] = [] }
      return [nil, { "body" => ["The request body must be a JSON object."] }] unless input.is_a?(Hash)

      url = validate_url(input["url"], errors)
      title = validate_title(input["title"], errors)
      tags = validate_tags(input["tags"], errors)

      errors.empty? ? [{ url: url, title: title, tags: tags }, {}] : [nil, errors]
    end

    def validate_url(value, errors)
      if value.nil? || (value.is_a?(String) && value.strip.empty?)
        errors["url"] << "The url field is required."
        return nil
      end
      unless value.is_a?(String)
        errors["url"] << "The url must be a string."
        return nil
      end

      value = value.strip
      if value.length > MAX_URL
        errors["url"] << "The url may not be longer than #{MAX_URL} characters."
        return nil
      end

      uri = begin
        URI.parse(value)
      rescue URI::InvalidURIError
        nil
      end
      unless uri.is_a?(URI::HTTP) && uri.host && !uri.host.empty?
        errors["url"] << "The url must be a valid http or https URL."
        return nil
      end
      value
    end

    def validate_title(value, errors)
      return nil if value.nil?
      unless value.is_a?(String)
        errors["title"] << "The title must be a string."
        return nil
      end

      value = value.strip
      errors["title"] << "The title may not be longer than #{MAX_TITLE} characters." if value.length > MAX_TITLE
      value.empty? ? nil : value
    end

    def validate_tags(value, errors)
      return [] if value.nil?
      unless value.is_a?(Array)
        errors["tags"] << "The tags must be a list of strings."
        return []
      end
      errors["tags"] << "No more than #{MAX_TAGS} tags are allowed." if value.size > MAX_TAGS

      tags = []
      value.each_with_index do |tag, i|
        key = "tags.#{i}"
        if !tag.is_a?(String)
          errors[key] << "Each tag must be a string."
        elsif tag.strip.empty?
          errors[key] << "Tags must not be empty."
        elsif tag.strip.length > MAX_TAG
          errors[key] << "Each tag may not be longer than #{MAX_TAG} characters."
        else
          tags << tag.strip
        end
      end
      tags.uniq
    end
  end
end
