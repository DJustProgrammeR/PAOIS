FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/iss-dashboard ./cmd

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build --chown=nonroot:nonroot /out/iss-dashboard /app/iss-dashboard
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/iss-dashboard"]
