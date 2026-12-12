# gblog: one static binary. The templ output and the Tailwind CSS are generated and committed
# (bin/ci checks they are current), so the image build needs only the Go toolchain.
FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gblog ./cmd/gblog

# distroless/static has CA certificates and no shell; the binary also embeds tzdata.
FROM gcr.io/distroless/static-debian12:nonroot AS runtime
COPY --from=build /out/gblog /usr/local/bin/gblog
# Same UID/GID as the Laravel containers, so the existing data directory keeps working.
USER 1000:1000
ENV GBLOG_LISTEN=:8080 DB_DATABASE=/data/database.sqlite
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gblog"]
CMD ["serve"]
