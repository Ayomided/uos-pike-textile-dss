FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pike ./cmd/
RUN mkdir /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/pike /pike
COPY --from=build --chown=65532:65532 /out/data /data
ENV PIKE_ADDR=:8080 PIKE_DB=/data/pike.db
VOLUME /data
ENTRYPOINT ["/pike", "serve"]
