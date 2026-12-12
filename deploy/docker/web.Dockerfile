# syntax=docker/dockerfile:1
FROM node:24-alpine AS build
WORKDIR /app
RUN corepack enable
COPY package.json pnpm-lock.yaml ./
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile
COPY . .
RUN pnpm build

FROM nginxinc/nginx-unprivileged:1.28-alpine AS run
COPY <<'CONF' /etc/nginx/templates/default.conf.template
# 3080 is a hospital's plain-HTTP local door: the backend leaves its session cookie non-Secure only there.
map $server_port $forwarded_proto {
    3080    http;
    default "";
}
server {
    listen 3000;
    listen 3080;
    root /usr/share/nginx/html;
    location /assets/ { expires 1y; add_header Cache-Control "public, immutable"; }
    # nginx's mime.types has no .mjs: served as octet-stream, the MapLibre worker refuses to start.
    location ~* \.mjs$ { types { text/javascript mjs; } expires 1y; add_header Cache-Control "public, immutable"; }
    location /api/ {
        proxy_pass http://${NODE_UPSTREAM};
        proxy_set_header X-Forwarded-Proto $forwarded_proto;
        proxy_set_header Host $host;
        proxy_set_header X-Request-Id $request_id;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        client_max_body_size 20m;
    }
    location = /api/v1/events {
        proxy_pass http://${NODE_UPSTREAM};
        proxy_set_header X-Forwarded-Proto $forwarded_proto;
        proxy_set_header Host $host;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 1h;
    }
    location / { try_files $uri /index.html; }
}
CONF
ENV NGINX_ENVSUBST_FILTER=^NODE_UPSTREAM$
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 3000 3080
HEALTHCHECK --interval=5s --timeout=3s --retries=10 CMD wget -qO /dev/null http://127.0.0.1:3000/ || exit 1
