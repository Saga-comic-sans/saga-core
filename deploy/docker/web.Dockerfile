# syntax=docker/dockerfile:1
# Build context: web/. Builds the Vite single-page app and serves it as static
# files. The app runs on in-memory mock data, so it needs no backend.
FROM node:24-alpine AS build
WORKDIR /app
RUN corepack enable
COPY package.json pnpm-lock.yaml ./
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile
COPY . .
RUN pnpm build

FROM nginxinc/nginx-unprivileged:1.28-alpine AS run
COPY <<'CONF' /etc/nginx/conf.d/default.conf
server {
    listen 3000;
    root /usr/share/nginx/html;
    location /assets/ { expires 1y; add_header Cache-Control "public, immutable"; }
    # Client-side routing: unknown paths fall back to the app shell.
    location / { try_files $uri /index.html; }
}
CONF
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 3000
HEALTHCHECK --interval=5s --timeout=3s --retries=10 CMD wget -qO /dev/null http://127.0.0.1:3000/ || exit 1
