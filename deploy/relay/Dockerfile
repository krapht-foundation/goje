# Build from the repository root: docker build -f deploy/relay/Dockerfile -t goje-relay .
# The golang:1.27 tag follows the module's Go 1.27 floor; GOTOOLCHAIN=auto fetches the
# exact patch release that go.mod names when the image is older.
FROM golang:1.27 AS build
ENV CGO_ENABLED=0 GOTOOLCHAIN=auto
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /relay ./cmd/relay

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /relay /relay
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/relay", "-addr", ":8080"]
