# The Vesmo backend image: one static Go binary on a distroless base, run as a
# non-root user. Migrations, legal texts and logos are embedded in the binary.
#   docker build -t vesmo-api:<sha> backend
#   docker run --rm --env-file .env vesmo-api:<sha> migrate
FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/vesmo ./cmd/vesmo

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/vesmo /vesmo
USER nonroot:nonroot
# The base has no shell or curl: the binary checks itself, on the port in HTTP_ADDR.
HEALTHCHECK --interval=10s --timeout=5s --start-period=60s --retries=3 CMD ["/vesmo", "healthcheck"]
ENTRYPOINT ["/vesmo"]
CMD ["serve"]
