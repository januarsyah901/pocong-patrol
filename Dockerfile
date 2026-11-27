FROM golang:1.23-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./cmd/server

FROM alpine:3.22
WORKDIR /app
COPY --from=build /out/server /usr/local/bin/server
ENV PORT=8080
EXPOSE ${PORT}
ENTRYPOINT ["/usr/local/bin/server"]
