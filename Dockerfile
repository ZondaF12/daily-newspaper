FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/app

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 paper
WORKDIR /app
COPY --from=build /out/app ./app
USER paper
ENV PORT=8080
EXPOSE 8080
CMD ["./app", "serve"]
