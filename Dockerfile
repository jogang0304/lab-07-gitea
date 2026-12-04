# Build stage: a static binary with the commit in /version.
FROM golang:1.27.2 AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X notes/internal/version.Version=${VERSION}" \
    -o /out/notes ./cmd/notes

# Runtime stage: no shell, no package manager, runs as an unprivileged user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/notes /notes
EXPOSE 8080
ENTRYPOINT ["/notes"]
