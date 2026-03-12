FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 go build -o /urlshort .

FROM scratch
COPY --from=build /urlshort /urlshort
EXPOSE 8080
ENTRYPOINT ["/urlshort"]
