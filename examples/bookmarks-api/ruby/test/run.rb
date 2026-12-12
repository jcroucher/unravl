# frozen_string_literal: true

# ./run test [files] [minitest args]: loads the given test files, or all of them.
files = ARGV.select { _1.end_with?(".rb") }
ARGV.reject! { _1.end_with?(".rb") }
files = Dir[File.join(__dir__, "**/*_test.rb")].sort if files.empty?
files.each { require File.expand_path(_1) }
