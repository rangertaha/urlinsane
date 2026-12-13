FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG COMMIT=unknown
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X github.com/rangertaha/urlinsane/internal.COMMIT=${COMMIT}" \
    -o /out/urlinsane ./cmd/urlinsane

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/urlinsane /usr/local/bin/urlinsane
# Extracted dataset and GeoIP data are cached here between runs.
VOLUME ["/home/nonroot/.config/urlinsane"]
ENTRYPOINT ["urlinsane"]
CMD ["--help"]
