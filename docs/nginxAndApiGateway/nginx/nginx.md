# Nginx Configuration Documentation

## 1. Overview

Nginx acts as the **reverse proxy and HTTPS entry point** for the Campus application.

It receives incoming HTTP/HTTPS requests and forwards them to the appropriate internal service:

- **API Gateway:** Handles requests starting with `/api/`.
- **Frontend:** Handles all other application requests.
- **Monitoring:** Exposes Nginx statistics through the `stub_status` endpoint.

Nginx also provides:

- HTTP-to-HTTPS redirection.
- TLS encryption.
- HTTP/2 support.
- Reverse proxy connection management.
- Request and connection timeouts.
- WebSocket support for the Frontend.
- Basic request-size restrictions.
- Monitoring integration.

## 2. Nginx Process Configuration

```nginx
worker_processes 2;

events {
    worker_connections 1024;
}
```

### `worker_processes 2;`

Defines the number of Nginx worker processes.

A worker process handles incoming connections and processes requests.

In this configuration:

- Nginx starts two worker processes.
- Each worker can handle connections independently.
- Multiple workers allow Nginx to process requests concurrently.

The value `2` is fixed. It does not automatically adapt to the number of CPU cores.

### `worker_connections 1024;`

Defines the maximum number of simultaneous connections each worker process can handle.

With two workers:

```text
2 workers × 1024 connections = 2048 connections
```

This is a theoretical connection limit, not a guarantee of 2048 simultaneous client requests.

A reverse proxy also uses connections to upstream services. Therefore, client connections and upstream connections both consume connection capacity.

The actual limit can also be affected by operating-system file descriptor limits.

## 3. HTTP Configuration

```nginx
http {
    client_max_body_size 15M;
    client_header_timeout 15s;
    client_body_timeout 30s;
    send_timeout 30s;
}
```

The `http` block contains configuration shared by HTTP servers and locations unless overridden.

### `client_max_body_size 15M;`

Limits the maximum size of a client request body to 15 MB.

For example:

- A request containing a 5 MB file is accepted by this size restriction.
- A request containing a 20 MB file is rejected with HTTP `413 Request Entity Too Large`.

This helps prevent excessively large request bodies from consuming server resources.

### `client_header_timeout 15s;`

Defines how long Nginx waits to receive the complete request headers from a client.

If the client does not send the headers within the allowed time, Nginx closes the connection.

### `client_body_timeout 30s;`

Defines the maximum time between successive read operations while receiving the request body.

This is not the total allowed upload duration. It limits the time a client can remain inactive while sending its body.

### `send_timeout 30s;`

Defines the maximum time between successive write operations when sending a response to a client.

If the client stops receiving data for too long, Nginx closes the connection.

## 4. WebSocket Connection Mapping

```nginx
map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}
```

This configuration creates a variable named `$connection_upgrade`.

It determines the appropriate `Connection` header value based on the client's `Upgrade` header.

### Variables

- `$http_upgrade`: Contains the incoming HTTP Upgrade header.
- `$connection_upgrade`: Contains the mapped value used when forwarding the request.

### How it works

**When a client requests a WebSocket connection:**

```http
Upgrade: websocket
```

Nginx sets:

```http
Connection: upgrade
```

This allows the connection to be upgraded from HTTP to WebSocket.

**When the client does not request an upgrade:**

Nginx sets:

```http
Connection: close
```

This mapping is used by the Frontend proxy configuration.

## 5. Upstream Services

An upstream defines a group of backend servers to which Nginx can forward requests.

### API Gateway upstream

```nginx
upstream api_gateway {
    server api-gateway:8080;
    keepalive 32;
}
```

The upstream is named `api_gateway`.

Its backend is:

```text
api-gateway:8080
```

This refers to the API Gateway service running inside the Docker network.

Nginx uses the Docker service name `api-gateway` instead of `localhost` because `localhost` inside the Nginx container refers to the Nginx container itself.

### Frontend upstream

```nginx
upstream frontend {
    server frontend:3000;
    keepalive 32;
}
```

The upstream is named `frontend`.

It forwards requests to the Frontend service on port `3000`.

### `keepalive 32;`

Enables a cache of up to 32 idle persistent connections per worker process for the upstream.

This allows Nginx to reuse existing connections instead of establishing a new connection for every request.

Important: this is not a limit of 32 active connections.

## 6. HTTP Server: Redirect to HTTPS

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name localhost;

    return 308 https://$host$request_uri;
}
```

This server handles incoming HTTP requests on port `80`.

### `listen 80;`

Listens for HTTP requests over IPv4.

### `listen [::]:80;`

Listens for HTTP requests over IPv6.

### `server_name localhost;`

Defines the hostname handled by this server.

### `return 308 https://$host$request_uri;`

Redirects incoming HTTP requests to HTTPS.

The response status is `308 Permanent Redirect`.

The variables are:

- `$host`: The requested hostname.
- `$request_uri`: The original request URI, including its query string.

Example:

```text
Incoming:
http://localhost/api/v1/identity/auth/login

Redirect:
https://localhost/api/v1/identity/auth/login
```

HTTP status `308` preserves the original HTTP method and request body when redirecting.

This means a POST request remains a POST request after redirection.

## 7. HTTPS Server

```nginx
server {
    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;

    server_name localhost;

    ssl_certificate /etc/nginx/certs/cert.pem;
    ssl_certificate_key /etc/nginx/certs/key.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
}
```

This server handles encrypted HTTPS requests on port `443`.

### Listening configuration

- `listen 443 ssl;`: Enables HTTPS over IPv4.
- `listen [::]:443 ssl;`: Enables HTTPS over IPv6.
- `http2 on;`: Enables HTTP/2 for this server.

HTTP/2 provides improvements such as multiplexing multiple requests over a single connection.

Note: `http2 on;` requires a sufficiently recent Nginx version. Older versions use `listen 443 ssl http2;` instead.

### TLS certificate

```nginx
ssl_certificate /etc/nginx/certs/cert.pem;
ssl_certificate_key /etc/nginx/certs/key.pem;
```

These directives specify the TLS certificate and its private key.

- `cert.pem`: The server's certificate.
- `key.pem`: The corresponding private key.

The files are mounted into the Nginx container through the Docker configuration.

### TLS protocols

```nginx
ssl_protocols TLSv1.2 TLSv1.3;
```

Allows TLS versions 1.2 and 1.3.

Older versions, such as TLS 1.0 and TLS 1.1, are not enabled.

## 8. API Gateway Reverse Proxy

```nginx
location /api/ {
    proxy_pass http://api_gateway;
    proxy_http_version 1.1;

    proxy_set_header Connection "";
    proxy_set_header Host $http_host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-Host $http_host;
    proxy_set_header X-Request-Id $request_id;

    proxy_connect_timeout 5s;
    proxy_send_timeout 30s;
    proxy_read_timeout 30s;
}
```

This location handles all requests whose URI starts with `/api/`.

For example:

```text
https://localhost/api/v1/identity/auth/login
```

The request is forwarded to the API Gateway.

### `proxy_pass http://api_gateway;`

Forwards the request to the API Gateway upstream.

Because `proxy_pass` does not specify a replacement URI, Nginx preserves the original request URI.

Example:

```text
Client:
https://localhost/api/v1/identity/auth/login

API Gateway:
http://api-gateway:8080/api/v1/identity/auth/login
```

Nginx does not remove `/api/` in this configuration.

The API Gateway is responsible for its own routing and any required prefix handling.

### `proxy_http_version 1.1;`

Uses HTTP/1.1 when communicating with the API Gateway.

This is important for persistent upstream connections and connection reuse.

### Proxy headers

These headers forward information about the original client request.

| Directive | Purpose |
|---|---|
| `Connection ""` | Removes the Connection header when forwarding to the API Gateway, allowing persistent upstream connections. |
| `Host $http_host` | Preserves the original Host header. |
| `X-Real-IP $remote_addr` | Sends the client's IP address. |
| `X-Forwarded-For $remote_addr` | Sends the client's IP address in the forwarded-for header. |
| `X-Forwarded-Proto $scheme` | Identifies the original request protocol, such as HTTPS. |
| `X-Forwarded-Host $http_host` | Preserves the original requested hostname. |
| `X-Request-Id $request_id` | Sends an Nginx-generated request identifier. |

### Proxy timeouts

```nginx
proxy_connect_timeout 5s;
proxy_send_timeout 30s;
proxy_read_timeout 30s;
```

**`proxy_connect_timeout 5s;`**

Maximum time allowed to establish a connection to the upstream service.

**`proxy_send_timeout 30s;`**

Maximum time between successive write operations while sending the request to the upstream.

**`proxy_read_timeout 30s;`**

Maximum time between successive read operations while receiving the response from the upstream.

These are not total request execution deadlines.

## 9. Frontend Reverse Proxy

```nginx
location / {
    proxy_pass http://frontend;
    proxy_http_version 1.1;

    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $connection_upgrade;

    proxy_set_header Host $http_host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-Host $http_host;
    proxy_set_header X-Request-Id $request_id;

    proxy_connect_timeout 5s;
    proxy_send_timeout 30s;
    proxy_read_timeout 30s;
}
```

This location handles requests that do not match the `/api/` location.

For example:

```text
https://localhost/
https://localhost/login
https://localhost/register
```

These requests are forwarded to the Frontend service.

### `proxy_pass http://frontend;`

Forwards requests to:

```text
http://frontend:3000
```

### WebSocket headers

```nginx
proxy_set_header Upgrade $http_upgrade;
proxy_set_header Connection $connection_upgrade;
```

These headers allow the Frontend to establish WebSocket connections when needed.

They are particularly useful for development features such as live reload and other WebSocket-based communication.

The `$connection_upgrade` variable comes from the `map` configuration explained earlier.

### Forwarded headers

The Frontend receives information about the original request:

- Original hostname.
- Client IP address.
- Forwarded IP chain.
- Original protocol.
- Request identifier.

One difference from the API Gateway location is:

```nginx
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
```

`$proxy_add_x_forwarded_for` preserves the existing forwarded-for chain and appends the current client IP.

## 10. Nginx Monitoring Server

```nginx
server {
    listen 8081;
    server_name localhost;

    location = /stub_status {
        stub_status;
    }

    location / {
        return 404;
    }
}
```

This server exposes Nginx's built-in status information.

It is intended for internal monitoring rather than normal application traffic.

### `listen 8081;`

Creates a separate monitoring listener on port `8081`.

### `location = /stub_status`

The `=` means an exact URI match.

Only this endpoint exposes the Nginx status page:

```text
http://nginx:8081/stub_status
```

### `stub_status;`

Enables Nginx's built-in status module.

It exposes information such as:

- Active connections.
- Accepted connections.
- Handled connections.
- Total requests.
- Reading connections.
- Writing connections.
- Waiting connections.

### `location / { return 404; }`

All other paths on this monitoring server return HTTP `404`.

This prevents the monitoring listener from becoming another application entry point.

### Prometheus integration

The Campus infrastructure uses an Nginx Prometheus Exporter.

The exporter reads the status endpoint and exposes metrics that Prometheus can scrape.

The monitoring flow is:

```text
Nginx
  |
  v
/stub_status
  |
  v
Nginx Prometheus Exporter
  |
  v
Prometheus
  |
  v
Grafana
```

## 11. Campus Request Flow

The following diagram shows how requests pass through the infrastructure.

```text
                 Client / Browser
                        |
                        |
                   HTTPS :443
                        |
                        v
                 +-------------+
                 |    Nginx    |
                 | Reverse     |
                 | Proxy       |
                 +-------------+
                        |
               +--------+--------+
               |                 |
          /api/*              Other paths
               |                 |
               v                 v
       +---------------+   +---------------+
       |  API Gateway  |   |   Frontend    |
       |    :8080      |   |     :3000     |
       +---------------+   +---------------+
               |
          +----+----+
          |         |
          v         v
      Identity   Housing
```

### Example 1: Login request

```text
1. Browser sends:
   POST https://localhost/api/v1/identity/auth/login

2. Nginx receives the HTTPS request.

3. Nginx matches location /api/.

4. Nginx forwards the request to api-gateway:8080.

5. API Gateway matches the Identity route.

6. API Gateway forwards the request to Identity.

7. Identity processes authentication.

8. The response travels back through the API Gateway and Nginx.

9. Browser receives the response.
```

### Example 2: Frontend request

```text
1. Browser requests:
   GET https://localhost/login

2. Nginx receives the request.

3. The request does not match /api/.

4. Nginx matches location /.

5. Nginx forwards the request to frontend:3000.

6. Frontend processes the request.

7. Nginx returns the response to the browser.
```

## 12. Important Configuration Considerations

### 12.1 API Gateway and Frontend use different forwarding behavior

The API Gateway location uses:

```nginx
proxy_set_header Connection "";
```

The Frontend location uses:

```nginx
proxy_set_header Upgrade $http_upgrade;
proxy_set_header Connection $connection_upgrade;
```

This is intentional:

- API Gateway: Uses persistent HTTP upstream connections.
- Frontend: Supports connection upgrades, including WebSockets.

### 12.2 Forwarded IP headers

The API Gateway currently uses:

```nginx
proxy_set_header X-Forwarded-For $remote_addr;
```

The Frontend uses:

```nginx
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
```

These have different behavior. The first replaces the forwarded-for value; the second appends to the existing chain.

If the API Gateway needs to preserve an existing trusted proxy chain, consider using `$proxy_add_x_forwarded_for` there as well. Only trust forwarded headers from known proxies.

### 12.3 Request ID propagation

Nginx uses:

```nginx
proxy_set_header X-Request-Id $request_id;
```

This provides a request identifier to the upstream service.

The API Gateway can use this identifier to correlate requests and logs across backend services.

If the application needs to preserve a client-supplied request ID, define and validate that behavior explicitly rather than blindly trusting incoming values.

### 12.4 TLS certificate management

The certificate and key must exist at the configured paths inside the Nginx container.

For local development, a self-signed certificate may be used. Production deployments should use certificates issued and renewed through an appropriate certificate authority process.

### 12.5 Monitoring endpoint access

The `stub_status` listener should remain internal to the Docker network or otherwise protected by network access controls.

It should not be exposed publicly without an explicit security requirement.

## 13. Configuration Validation

Before applying changes, validate the Nginx configuration:

```bash
docker compose -f infra/compose/docker-compose.yml exec nginx nginx -t
```

Reload Nginx after successful validation:

```bash
docker compose -f infra/compose/docker-compose.yml exec nginx nginx -s reload
```

Check Nginx status:

```bash
docker compose -f infra/compose/docker-compose.yml exec nginx wget -qO- http://127.0.0.1:8081/stub_status
```

Check HTTPS:

```bash
curl -k -i https://localhost/
```

Check HTTP redirection:

```bash
curl -i http://localhost/
```

Check API Gateway routing:

```bash
curl -k -i https://localhost/api/v1/identity/healthz
```

The API endpoint used for testing must exist in the current API Gateway and backend configuration.

## 14. Summary

Nginx is the public entry point of the Campus application.

Its responsibilities are:

1. Accept incoming HTTP and HTTPS connections.
2. Redirect HTTP traffic to HTTPS.
3. Terminate TLS connections.
4. Route `/api/` requests to the API Gateway.
5. Route frontend requests to the Frontend service.
6. Support WebSocket connections for the Frontend.
7. Manage upstream connections and timeouts.
8. Propagate request and client information.
9. Expose status information for Prometheus monitoring.

Nginx does not implement application authentication, business logic, or backend service routing decisions. Those responsibilities belong to the API Gateway and the application services.