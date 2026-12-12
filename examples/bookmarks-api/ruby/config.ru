# frozen_string_literal: true

# Rack entry point (Laravel Cloud's Rack launcher runs this if no start command is set).
# Locally and on Cloud the app is served by `bundle exec ./artisan serve`.
require_relative "bootstrap/app"

run App.create
