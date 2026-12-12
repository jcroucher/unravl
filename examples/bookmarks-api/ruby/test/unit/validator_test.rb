# frozen_string_literal: true

require "test_helper"

class ValidatorTest < Minitest::Test
  def url?(value) = App::Validator.url?(value)

  def test_urls_that_pass
    ["https://example.com", "HTTP://EXAMPLE.COM", "https://例え.jp", "https://example.com:99999", "http://localhost:8000/x",
     "https://user:pass@example.com/p?q=1#f", "http://127.0.0.1", "http://[::1]:80/", "https://a-b.example.co.uk/%20x"].each do |url|
      assert url?(url), url
    end
  end

  def test_urls_that_fail
    ["https://", "http:///x", "https://example.com/a b", "ftp://example.com", "//example.com", "https://exa mple.com",
     "https://example.com/\u0001", "http://[::zz]/", "http://example.com:/", "mailto:a@example.com", "https://a_b.example"].each do |url|
      refute url?(url), url
    end
  end

  def test_returns_only_declared_fields
    out = App::Validator.validate({ "url" => "https://a.example", "extra" => 1 }, { "url" => [:required, :string] })
    assert_equal({ "url" => "https://a.example" }, out)
  end
end
