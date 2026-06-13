FROM node:20-alpine AS builder

WORKDIR /app
COPY package.json package-lock.json* ./
RUN npm i

COPY . .
RUN npm run build:prod

# Angular 17 esbuild output lands in dist/{name}/browser/
FROM nginx:alpine

COPY --from=builder /app/dist/docker-session-ui/browser /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 80
