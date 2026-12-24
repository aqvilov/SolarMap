FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod *.go solar.json ./
COPY web ./web
RUN go test ./... && CGO_ENABLED=0 go build -o /solarmap .
FROM scratch
COPY --from=build /solarmap /solarmap
ENV ADDR=:8080
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/solarmap"]
