# One build stage serves all three images, so the dependencies they share
# compile once.  Pick an image with --target.
FROM golang:1.27.5-alpine AS build

WORKDIR /go/src/app
COPY . .
RUN export CGO_ENABLED=0 GOOS=linux && \
    go build -o /go/bin/team-srv          ./team-srv/cmd && \
    go build -o /go/bin/auth-srv          ./adb2c/cmd/auth-srv && \
    go build -o /go/bin/api-connector-srv ./adb2c/cmd/api-connector-srv

FROM alpine:3 AS runtime
# Links the published packages to this repository.
LABEL org.opencontainers.image.source="https://github.com/Miruken-Go/demo.microservice"
ARG app_version="0.0.0.0"
ARG app_source_url="https://github.com/Miruken-Go/demo.microservice"
ENV App__Version=$app_version
ENV App__Source__Url=$app_source_url
EXPOSE 8080

FROM runtime AS team-srv
COPY --from=build /go/bin/team-srv /app/team-srv
CMD ["/app/team-srv"]

FROM runtime AS adb2c-auth-srv
COPY --from=build /go/bin/auth-srv /app/auth-srv
CMD ["/app/auth-srv"]

FROM runtime AS adb2c-api-connector-srv
COPY --from=build /go/bin/api-connector-srv /app/api-connector-srv
CMD ["/app/api-connector-srv"]
