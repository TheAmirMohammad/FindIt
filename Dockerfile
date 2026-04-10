FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/findit ./cmd/findit && \
    CGO_ENABLED=0 go build -o /out/ingest ./cmd/ingest && \
    CGO_ENABLED=0 go build -o /out/gencatalog ./cmd/gencatalog

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/ /app/
WORKDIR /app
EXPOSE 8080
ENTRYPOINT ["/app/findit"]
