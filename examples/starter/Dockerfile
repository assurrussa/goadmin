FROM node:24-alpine AS assets
WORKDIR /src/resources
COPY resources/package.json resources/package-lock.json ./
RUN npm ci
COPY resources/ ./
COPY views/ /src/views/
ARG VITE_ADMIN_EXTENSION_MANIFESTS=""
ENV VITE_ADMIN_EXTENSION_MANIFESTS=$VITE_ADMIN_EXTENSION_MANIFESTS
# make check runs the frontend tests and type checks on the source revision.
RUN npm run build-only

FROM golang:1.27.3-alpine AS build
RUN apk add --no-cache git
WORKDIR /src/goadmin
COPY . .
COPY --from=assets /src/public/dist /src/goadmin/public/dist
WORKDIR /src/goadmin/examples/starter
ARG STARTER_BUILD_TAGS=""
RUN --mount=type=cache,id=goadmin-starter-modules,target=/go/pkg/mod \
    --mount=type=cache,id=goadmin-starter-build,target=/root/.cache/go-build \
    GOWORK=off go list -mod=readonly -m -json all > /tmp/starter-modules.json && \
    GOWORK=off go build -mod=readonly -tags="$STARTER_BUILD_TAGS" -o /tmp/goadmin-starter .

FROM alpine:3.22
RUN addgroup -S app && adduser -S -G app app && mkdir -p /data/uploads && chown -R app:app /data
COPY --from=build /tmp/goadmin-starter /usr/local/bin/goadmin-starter
COPY --from=build /tmp/starter-modules.json /usr/local/share/goadmin-starter/modules.json
USER app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/goadmin-starter"]
