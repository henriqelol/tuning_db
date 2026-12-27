FROM golang:1.22-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tunning_db .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /tunning_db /tunning_db
EXPOSE 8080
ENTRYPOINT ["/tunning_db"]
