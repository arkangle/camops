# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY src/go.mod src/go.sum ./
RUN go mod download
COPY src/ .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/atememu ./cmd/atememu

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/atememu /atememu
EXPOSE 9910/udp 8080/tcp
ENTRYPOINT ["/atememu"]
