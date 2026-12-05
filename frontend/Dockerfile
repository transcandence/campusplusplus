FROM node:24-alpine

WORKDIR /workspace

RUN corepack enable

# Copy only the workspace manifests first, so `pnpm install` is cached and
# source edits don't trigger a full reinstall.
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY frontend/package.json ./frontend/package.json
COPY platform/ts/api-client/package.json ./platform/ts/api-client/package.json
COPY platform/ts/ui/package.json ./platform/ts/ui/package.json
COPY services/housing/web/package.json ./services/housing/web/package.json
COPY services/identity/web/package.json ./services/identity/web/package.json

RUN CI=true pnpm install --frozen-lockfile

COPY . .

WORKDIR /workspace/frontend

EXPOSE 3000

CMD ["pnpm", "dev", "--hostname", "0.0.0.0"]
