FROM golang:1.23-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/team-task-api ./cmd/api

FROM alpine:3.21
RUN addgroup -S app && adduser -S app -G app
COPY --from=build /out/team-task-api /usr/local/bin/team-task-api
USER app
EXPOSE 8080
ENTRYPOINT ["team-task-api"]
