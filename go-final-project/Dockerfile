FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY docs ./docs
RUN --mount=type=tmpfs,target=/tmp \
    GOCACHE=/tmp/cache CGO_ENABLED=0 go build -o /out/ ./cmd/...

FROM scratch
ARG SERVICE=api
COPY --from=build /out/${SERVICE} /server
USER 10001
ENTRYPOINT ["/server"]
