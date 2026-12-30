# syntax=docker/dockerfile:1

FROM --platform=${BUILDPLATFORM} golang:1.26-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/lmux ./cmd

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/lmux /lmux
WORKDIR /
EXPOSE 9991
ENTRYPOINT ["/lmux"]
CMD ["serve"]
