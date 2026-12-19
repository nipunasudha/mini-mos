FROM node:26.15.1-slim AS build
WORKDIR /src
ENV NEXT_TELEMETRY_DISABLED=1
# Dependencies first, so source edits don't invalidate the download layer.
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM gcr.io/distroless/nodejs26-debian13:nonroot
WORKDIR /app
# standalone is the server plus only the packages it uses; static files are copied separately.
COPY --from=build /src/.next/standalone ./
COPY --from=build /src/.next/static ./.next/static
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=8080 HOSTNAME=0.0.0.0
USER nonroot
EXPOSE 8080
CMD ["server.js"]
