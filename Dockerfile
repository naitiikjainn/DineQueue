FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /dinequeue ./cmd/dinequeue

FROM alpine:3.23
COPY --from=build /dinequeue /usr/local/bin/dinequeue
USER 65532:65532
ENV ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/dinequeue"]
