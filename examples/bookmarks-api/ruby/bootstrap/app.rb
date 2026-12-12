# frozen_string_literal: true

require "rack"
require "rack/head"

module App
  ROOT = File.expand_path("..", __dir__)
end

require_relative "../config/app"
%w[support/env_file support/log support/http support/input support/router support/validator support/timestamp
   support/database support/migrator support/server models/user models/personal_access_token models/bookmark
   http/middleware/authenticate http/controllers/bookmark_controller http/kernel console/commands].each do |file|
  require_relative "../app/#{file}"
end
require_relative "../routes/api"

module App
  # The one place things are wired. Returns a Rack app that the server, the console and the
  # tests all use; it also exposes what commands and tests need (config, db, migrator).
  class Application
    attr_reader :config, :db

    def initialize(config, clock: -> { Time.now })
      @config = config
      @db = Database.new(config)
      @clock = clock
      router = App.routes(Router.new, bookmarks: BookmarkController.new(@db, clock), auth: Authenticate.new(@db, clock))
      @rack = Rack::Head.new(Kernel.new(router, config))
    end

    def call(env) = @rack.call(env)
    def migrator(out: $stdout) = Migrator.new(@db, File.join(ROOT, "database/migrations"), out:)
    def now = @clock.call
  end

  # Real environment variables over the local .env (which production doesn't need).
  def self.environment = EnvFile.load(File.join(ROOT, ".env"))

  def self.create(env = environment, **opts) = Application.new(Config.from_env(env), **opts)
end
