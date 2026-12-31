FROM golang:1.24-alpine AS builder
WORKDIR /src

COPY go.work ./
COPY atreus/ ./atreus/
COPY idl/ ./idl/
COPY app/isy/ ./app/isy/
COPY app/admin/go.mod ./app/admin/go.mod
COPY tools/isy/go.mod ./tools/isy/go.mod

RUN cd app/isy && CGO_ENABLED=0 GOOS=linux go build -o /out/isy-server ./cmd/isy

FROM alpine:3.21
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /out/isy-server ./isy-server
COPY deploy/sql/isy_init.sql ./deploy/sql/isy_init.sql
COPY app/isy/configs/ ./configs/

ENV ISY_DB_PATH=/app/data/isy.db
ENV ISY_INIT_SQL=/app/deploy/sql/isy_init.sql
ENV ATREUS_HTTP_ADDR=0.0.0.0:8000
ENV ATREUS_GRPC_ADDR=0.0.0.0:9000

EXPOSE 8000 9000
VOLUME ["/app/data"]
CMD ["./isy-server", "-conf", "./configs/config.local.yaml"]
