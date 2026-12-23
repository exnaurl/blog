FROM golang:1.27-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/blog .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /out/blog /usr/local/bin/blog

ENV BLOG_DATA_DIR=/data
EXPOSE 8080 8081
ENTRYPOINT ["/usr/local/bin/blog"]