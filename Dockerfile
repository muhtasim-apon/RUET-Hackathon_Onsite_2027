# The web pages
FROM node:24-alpine AS pages
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web ./
RUN npm run build

# The service
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/server

# distroless has no shell, and brings certificates and a user without root rights
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /server /server
COPY --from=pages /web/dist /web/dist
ENV WEB_DIR=/web/dist
ENTRYPOINT ["/server"]
