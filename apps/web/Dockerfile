# Build context: the repository root, because the app reads packages/shared.
# The result is the same on every processor, so it is built once.
FROM --platform=$BUILDPLATFORM node:26-alpine AS build
WORKDIR /src/apps/web
COPY apps/web/package.json apps/web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY packages/shared /src/packages/shared
COPY apps/web ./
ARG VITE_GOOGLE_CLIENT_ID=
ARG VITE_DEV_LOGIN=false
ENV VITE_GOOGLE_CLIENT_ID=$VITE_GOOGLE_CLIENT_ID VITE_DEV_LOGIN=$VITE_DEV_LOGIN
RUN npm run build

FROM nginx:alpine
COPY apps/web/nginx/default.conf /etc/nginx/conf.d/default.conf
COPY apps/web/nginx/headers.conf /etc/nginx/headers.conf
COPY --from=build /src/apps/web/dist /usr/share/nginx/html
EXPOSE 80
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --start-interval=1s CMD ["wget", "-qO", "/dev/null", "http://127.0.0.1/index.html"]
