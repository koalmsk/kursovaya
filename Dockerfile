FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
ARG SERVICE
RUN CGO_ENABLED=0 go build -trimpath -o /service ./cmd/$SERVICE

FROM scratch
COPY --from=build /service /service
USER 65532:65532
ENTRYPOINT ["/service"]
