# Build from the repository root: docker build -f web/Dockerfile .
FROM node:24-alpine AS dependencies
WORKDIR /app
COPY web/package.json web/package-lock.json ./
RUN npm ci

FROM node:24-alpine AS build
WORKDIR /app
COPY --from=dependencies /app/node_modules ./web/node_modules
COPY web/ ./web/
WORKDIR /app/web
ARG NEXT_PUBLIC_GOMARKET_API_URL=
ENV NEXT_PUBLIC_GOMARKET_API_URL=${NEXT_PUBLIC_GOMARKET_API_URL} \
    NEXT_TELEMETRY_DISABLED=1
RUN npm run build

FROM node:24-alpine AS runtime
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    HOSTNAME=0.0.0.0 \
    PORT=3000
WORKDIR /app
RUN addgroup -S nextjs && adduser -S -G nextjs nextjs
COPY --from=build --chown=nextjs:nextjs /app/web/.next/standalone ./
COPY --from=build --chown=nextjs:nextjs /app/web/.next/static ./.next/static
COPY --from=build --chown=nextjs:nextjs /app/web/public ./public
USER nextjs:nextjs
EXPOSE 3000
CMD ["node", "server.js"]
