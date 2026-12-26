FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=0.0.0-dev
ARG GIT_COMMIT=unknown
ARG BUILD_DATE=unknown

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY idmagic ./idmagic
ENV GOOS=$TARGETOS GOARCH=$TARGETARCH
RUN mkdir -p /out && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/ambi/idmagic/idmagic/shared/version.Version=${VERSION} -X github.com/ambi/idmagic/idmagic/shared/version.GitCommit=${GIT_COMMIT} -X github.com/ambi/idmagic/idmagic/shared/version.BuildDate=${BUILD_DATE}" -o /out/idmagic ./idmagic/cmd/idmagic && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/ambi/idmagic/idmagic/shared/version.Version=${VERSION} -X github.com/ambi/idmagic/idmagic/shared/version.GitCommit=${GIT_COMMIT} -X github.com/ambi/idmagic/idmagic/shared/version.BuildDate=${BUILD_DATE}" -o /out/idmagic-worker ./idmagic/cmd/idmagic-worker && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/ambi/idmagic/idmagic/shared/version.Version=${VERSION} -X github.com/ambi/idmagic/idmagic/shared/version.GitCommit=${GIT_COMMIT} -X github.com/ambi/idmagic/idmagic/shared/version.BuildDate=${BUILD_DATE}" -o /out/idmagic-batch ./idmagic/cmd/idmagic-batch && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/idmagic-seed ./idmagic/cmd/idmagic-seed

FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /app
COPY --from=build /out/idmagic /app/idmagic

COPY --from=build /out/idmagic-worker /app/idmagic-worker
COPY --from=build /out/idmagic-batch /app/idmagic-batch
COPY --from=build /out/idmagic-seed /app/idmagic-seed
COPY spec /app/spec
COPY idmagic/seed /app/seed
COPY infra/schema /app/infra/schema
EXPOSE 8080
ENTRYPOINT ["/app/idmagic"]
