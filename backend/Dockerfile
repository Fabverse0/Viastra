FROM golang:1.27.5-alpine3.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /api ./cmd/api

# Includes CA certificates and time zone data, and runs as a non-root user.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /api /api
EXPOSE 8081
ENTRYPOINT ["/api"]
