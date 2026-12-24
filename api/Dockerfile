FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /bin/api ./cmd/api

# Alpine em vez de scratch: traz o wget usado no healthcheck.
FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /bin/api /usr/local/bin/api
USER nobody
EXPOSE 8080
ENTRYPOINT ["api"]
