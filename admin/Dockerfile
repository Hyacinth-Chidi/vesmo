# The admin panel: built with Node, served by nginx (rules in nginx.conf.template).
#   docker build -t vesmo-admin admin
#   docker run -e API_UPSTREAM=http://<api>:8420 -p 8090:80 vesmo-admin
FROM node:26-slim AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:1.30-alpine
# Only this name is filled in; nginx's own $variables are left alone.
ENV NGINX_ENVSUBST_FILTER=^API_UPSTREAM$
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /src/out /usr/share/nginx/html
EXPOSE 80
HEALTHCHECK --interval=10s --timeout=5s --start-period=15s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1/ || exit 1
