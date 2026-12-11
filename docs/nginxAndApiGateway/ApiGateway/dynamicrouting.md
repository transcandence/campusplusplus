# Campus++ API Gateway — Dynamic Routing Overview

## 1. Introduction

Dynamic Routing allows the API Gateway to forward incoming requests to the correct backend service based on the request URL.

Instead of hardcoding routing logic for every service, the gateway uses a central `routes.yaml` configuration file to define where requests should go.

This makes it easier to manage existing services and add new ones without changing the core routing logic.

## 2. Architecture

The request follows this path:

**Client → Nginx → API Gateway → Reverse Proxy → Backend Service**

The API Gateway identifies the appropriate backend using the request path and the routing configuration.

## 3. Routing Configuration

Routes are defined in:

`api-gateway/config/routes.yaml`

Currently, the configuration contains three routes:

| Route | Incoming prefix | Backend |
|---|---|---|
| Identity | `/api/v1/identity` | `identity:8080` |
| Housing | `/api/v1/housing` | `housing:8080` |
| Health | `/healthz` | `identity:8080` |

The configuration also defines `strip_prefix`, which determines whether part of the incoming URL should be removed before forwarding the request.

## 4. How It Works

1. A client sends a request through Nginx.
2. Nginx forwards the request to the API Gateway.
3. The gateway checks the request path against the configured routes.
4. It selects the matching backend service.
5. It applies the configured path transformation.
6. The reverse proxy forwards the request to the selected backend.
7. The backend processes the request and returns a response through the gateway.

## 5. Example

A request to:

`/api/v1/identity/auth/login`

Matches the Identity route:

- **Incoming path:** `/api/v1/identity/auth/login`
- **Upstream:** `http://identity:8080`
- **Prefix removed:** `/api/v1`
- **Forwarded path:** `/identity/auth/login`

The gateway forwards the request to the Identity service using the rewritten path.

## 6. Benefits

- **Centralized configuration:** All backend routes are defined in one file.
- **Flexibility:** New backend routes can be added through configuration.
- **Separation of concerns:** Routing decisions are separated from business logic.
- **Maintainability:** Changes to backend destinations do not require rewriting the routing mechanism.

## 7. Summary

Dynamic Routing provides a configurable way to connect the API Gateway to backend services. It matches incoming request paths with configured routes, selects the appropriate upstream, and forwards requests through the reverse proxy.

It keeps the gateway flexible and makes backend service management easier.