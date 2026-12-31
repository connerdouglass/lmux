# syntax=docker/dockerfile:1

FROM --platform=${BUILDPLATFORM} golang:1.26-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    VERSION="${VERSION}" COMMIT="${COMMIT}" \
    go build -trimpath -ldflags="$(VERSION="${VERSION}" COMMIT="${COMMIT}" ./scripts/build-ldflags.sh)" -o /out/lmux ./cmd

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/lmux /usr/local/bin/lmux
COPY --from=build /out/lmux /lmux
WORKDIR /
EXPOSE 9991
ENTRYPOINT ["/usr/local/bin/lmux"]
CMD ["serve"]
