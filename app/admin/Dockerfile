FROM golang:1.24-alpine AS builder
WORKDIR /src

COPY go.work ./
COPY atreus/ ./atreus/
COPY idl/ ./idl/
COPY app/admin/ ./app/admin/
COPY app/isy/go.mod ./app/isy/go.mod
COPY tools/isy/go.mod ./tools/isy/go.mod

RUN cd app/admin && CGO_ENABLED=0 GOOS=linux go build -o /out/admin-server ./cmd/admin

FROM alpine:3.21
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /out/admin-server ./admin-server
COPY deploy/sql/admin_init.sql ./deploy/sql/admin_init.sql
COPY app/admin/configs/ ./configs/

ENV ADMIN_DB_PATH=/app/data/admin.db
ENV ADMIN_INIT_SQL=/app/deploy/sql/admin_init.sql
ENV ATREUS_ADMIN_HTTP_ADDR=0.0.0.0:8001
ENV ATREUS_ADMIN_GRPC_ADDR=0.0.0.0:9001

EXPOSE 8001 9001
VOLUME ["/app/data"]
CMD ["./admin-server", "-conf", "./configs/config.local.yaml"]
