FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum *.go solar.json ./
COPY web ./web
RUN go test ./... && CGO_ENABLED=0 go build -o /solarmap .
RUN mkdir /data
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build --chown=65532:65532 /data /data
ENV DATA_DIR=/data
COPY --from=build /solarmap /solarmap
ENV ADDR=:8080
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/solarmap"]
