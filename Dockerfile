FROM golang:1-alpine AS build
WORKDIR /src
COPY . .
# Commit go.sum after your first local 'go mod tidy'.
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -o /workbench ./cmd/workbench

FROM crowdsecurity/crowdsec:latest
COPY --from=build /workbench /usr/local/bin/workbench
COPY --chmod=755 entrypoint.sh /entrypoint.sh
ENTRYPOINT ["/entrypoint.sh"]
