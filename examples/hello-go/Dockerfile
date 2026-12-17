# Stage 1: compile. Has the Go toolchain (~300 MB), used only to build.
# It runs on the build machine's own CPU ($BUILDPLATFORM) and cross-compiles for the
# target CPU, so building the arm64 image on an amd64 runner needs no slow emulation.
FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/hello .

# Stage 2: run. Only the binary on a distroless base (~2 MB): no shell, no package
# manager, runs as a non-root user. Less to download, less to attack.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/hello /hello
EXPOSE 8080
# Numeric (65532 is distroless's "nonroot"): Kubernetes can only verify runAsNonRoot
# for a numeric user, and refuses to start the container otherwise.
USER 65532:65532
ENTRYPOINT ["/hello"]
