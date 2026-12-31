FROM node:22-alpine AS builder
WORKDIR /app
RUN corepack enable

COPY pnpm-workspace.yaml package.json ./
COPY tools/pb_to_ts/ ./tools/pb_to_ts/
COPY web/admin/ ./web/admin/

ARG NEXT_PUBLIC_ADMIN_API_URL
ENV NEXT_PUBLIC_ADMIN_API_URL=${NEXT_PUBLIC_ADMIN_API_URL}

RUN pnpm install --no-frozen-lockfile
RUN pnpm --dir tools/pb_to_ts build
RUN pnpm --dir web/admin run build

FROM node:22-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production
RUN corepack enable

COPY --from=builder /app/node_modules ./node_modules
COPY --from=builder /app/tools/pb_to_ts ./tools/pb_to_ts
COPY --from=builder /app/web/admin ./web/admin

EXPOSE 3000
CMD ["pnpm", "--dir", "web/admin", "start"]
