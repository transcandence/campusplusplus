FROM node:24-alpine AS frontend

WORKDIR /workspace

RUN corepack enable

COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY frontend/package.json ./frontend/package.json
COPY services/identity/web/package.json ./services/identity/web/package.json
COPY services/housing/web/package.json ./services/housing/web/package.json
COPY platform/ts/ui/package.json ./platform/ts/ui/package.json
COPY platform/ts/api-client/package.json ./platform/ts/api-client/package.json
RUN pnpm install --filter '@campus/frontend...' --frozen-lockfile

COPY frontend/ ./frontend/
COPY platform/ts/ui/ ./platform/ts/ui/
COPY platform/ts/api-client/ ./platform/ts/api-client/
WORKDIR /workspace/frontend
EXPOSE 3000
CMD ["pnpm", "dev", "--hostname", "0.0.0.0"]
