# The website: built with Node, served by nginx (rules in nginx.conf.template).
#   docker build -t vesmo-landing landing
#   docker run -e API_UPSTREAM=http://<api>:8420 -p 8090:80 vesmo-landing
FROM node:26-slim AS build
WORKDIR /src
# Where the build reads the apps, countries and prices from.
ARG VESMO_API=https://api.vesmo.techfamz.com
# The app's Google Play page; empty hides the button.
ARG NEXT_PUBLIC_PLAY_URL=
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# Docker downloads this on every build and rebuilds the pages only if it
# changed, so a daily rebuild of the same commit still gets today's prices.
ADD ${VESMO_API}/v1/catalog/export /src/catalog.json
ENV VESMO_CATALOG_FILE=/src/catalog.json NEXT_PUBLIC_PLAY_URL=${NEXT_PUBLIC_PLAY_URL}
RUN npm run build

FROM nginx:1.30-alpine
# Only this name is filled in; nginx's own $variables are left alone.
ENV NGINX_ENVSUBST_FILTER=^API_UPSTREAM$
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /src/out /usr/share/nginx/html
EXPOSE 80
HEALTHCHECK --interval=10s --timeout=5s --start-period=15s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1/ || exit 1
