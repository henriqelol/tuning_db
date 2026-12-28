FROM golang:1.22-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tuning_db .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /tuning_db /tuning_db
EXPOSE 8080
ENTRYPOINT ["/tuning_db"]
