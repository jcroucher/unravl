# Production image: one AOT-compiled binary. Migrations are embedded; run `/app/app migrate --force`
# once per deploy, never in the start command.
FROM dart:stable AS build
WORKDIR /src
COPY pubspec.yaml pubspec.lock ./
RUN dart pub get
COPY . .
RUN dart run tool/embed_migrations.dart && dart compile exe bin/app.dart -o /src/app

FROM scratch
COPY --from=build /runtime/ /
COPY --from=build /src/app /app/app
WORKDIR /app
USER 65534:65534
ENV APP_ENV=production APP_DEBUG=false
EXPOSE 8000
CMD ["/app/app"]
