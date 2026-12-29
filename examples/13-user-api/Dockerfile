FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/user-api ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/user-api /user-api
EXPOSE 8080
ENTRYPOINT ["/user-api"]
