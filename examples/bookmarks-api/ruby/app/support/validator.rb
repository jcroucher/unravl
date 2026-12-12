# frozen_string_literal: true

require "ipaddr"

module App
  # Laravel's validation, for the rules this app uses: required, string, array, url, max.
  # Rules are given per field in order (required, type, format, size); "field.*" validates each
  # item of a list. Returns only the declared fields, or raises ValidationError (422).
  module Validator
    URL = %r{\A
      https?://
      (?:[^\s/?\#@]+@)?                                           # user:pass@
      (?<host>(?:[\p{L}\p{N}\p{M}-]+\.)*[\p{L}\p{N}\p{M}-]+|\[[0-9a-fA-F:.]+\])  # name, IPv4, [IPv6]
      (?::[0-9]+)?
      (?:[/?\#]\S*)?
    \z}xi

    module_function

    def validate(input, rules)
      errors = {}
      rules.each do |field, field_rules|
        if field.end_with?(".*")
          list = input[field.delete_suffix(".*")]
          next unless list.is_a?(Array)

          list.each_with_index { |item, i| check("#{field.delete_suffix('*')}#{i}", item, field_rules, errors) }
        else
          check(field, input[field], field_rules, errors)
        end
      end
      raise ValidationError.new(errors) unless errors.empty?

      rules.keys.reject { _1.end_with?(".*") }.to_h { [_1, present?(input[_1]) ? input[_1] : nil] }
    end

    def check(field, value, rules, errors)
      add = ->(message) { (errors[field] ||= []) << "The #{field} field #{message}." }
      unless present?(value)
        add.("is required") if rules.include?(:required)
        return
      end
      rules.each do |rule, arg|
        case rule
        when :string then value.is_a?(String) or return add.("must be a string")
        when :array then value.is_a?(Array) or return add.("must be an array")
        when :url then add.("must be a valid URL") unless url?(value)
        when :max
          if value.is_a?(Array)
            add.("must not have more than #{arg} items") if value.size > arg
          elsif value.length > arg
            add.("must not be greater than #{arg} characters")
          end
        end
      end
    end

    def present?(value) = !(value.nil? || value == "" || value == [])

    # Laravel's url:http,https: a domain name, IPv4 or [IPv6] host, any port digits, then an
    # optional path, query and fragment; no whitespace or control characters anywhere.
    def url?(value)
      return false if value.match?(/[[:cntrl:]]/)
      return false unless (m = URL.match(value))

      host = m[:host]
      !host.start_with?("[") || IPAddr.new(host[1..-2]).ipv6?
    rescue IPAddr::Error
      false
    end
  end
end
