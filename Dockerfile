# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/camemu ./cmd/camemu

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/camemu /camemu
EXPOSE 52381/udp 1259/udp 8080/tcp
ENTRYPOINT ["/camemu"]
