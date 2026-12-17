# Stage 1: compile. Has the Go toolchain (~300 MB), used only to build.
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/hello .

# Stage 2: run. Only the binary on a distroless base (~2 MB): no shell, no package
# manager, runs as a non-root user. Less to download, less to attack.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/hello /hello
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/hello"]
