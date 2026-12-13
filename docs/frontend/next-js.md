# Next.js Fundamentals

## 1. What is Next.js?

Next.js is a React framework used to build web applications.

React provides the tools to build UI components. Next.js adds features such as routing, server-side rendering, layouts, and data fetching.

```text
             Next.js
                |
       -------------------
       |         |       |
     React    Routing  Rendering
       |         |       |
       -------- App -------
```

## 2. How a Next.js Application Starts

When we start the development server, Next.js prepares the application and makes it available to the browser.

```text
Developer runs command
        |
Next.js development server
        |
Application starts
        |
Browser requests a page
        |
Next.js handles the request
```

## 3. Project Structure

Next.js uses files and folders to organize the application.

With the App Router, the `app` directory defines the routes.

```text
app/
 |
 ├── layout.tsx
 |
 ├── page.tsx
 |
 ├── login/
 |     └── page.tsx
 |
 └── profile/
       └── page.tsx
```

Each `page.tsx` creates a route:

- `app/page.tsx` → `/`
- `app/login/page.tsx` → `/login`
- `app/profile/page.tsx` → `/profile`

## 4. File-Based Routing

Next.js automatically creates routes based on the folder structure.

```text
Folder structure          URL

app/                      /
app/about/                /about
app/profile/              /profile
app/profile/settings/     /profile/settings
```

We do not need to manually configure every page route.

## 5. Layouts

A layout is a shared UI structure that wraps pages.

It helps avoid repeating elements such as headers, navigation bars, and footers.

```text
          Root Layout
          /          \
       Header       Footer
          |
        Page
       /    \
    Login   Register
```

Layouts can be nested, allowing different sections to have their own shared structure.

## 6. Server Components and Client Components

In the App Router, components are Server Components by default.

**Server Components:**
- Render on the server.
- Can access server-side resources.
- Do not handle browser interactions directly.

**Client Components:**
- Use the `"use client"` directive.
- Can use React hooks and browser APIs.
- Handle user interactions.

```text
          Next.js Page
                |
        Server Component
                |
        Client Component
           ("use client")
                |
        Clicks / State / Effects
```

A Client Component can still be pre-rendered on the server. `"use client"` does not mean it only renders in the browser.

## 7. The "use client" Directive

`"use client"` marks a module as part of the client-side component boundary.

```text
Server Component
       |
       └── Client Component
                |
          useState / useEffect
                |
          User interactions
```

The directive must appear before imports in the file.

## 8. How Next.js Renders a Page

Next.js can render pages on the server before sending them to the browser.

```text
Browser requests URL
        |
Next.js server
        |
Renders page
        |
HTML sent to browser
        |
Browser displays page
        |
JavaScript loads
        |
React hydrates Client Components
```

This allows users to see page content before all client-side JavaScript has loaded.

## 9. Rendering Strategies

Next.js supports different ways of producing page content.

**Static Rendering:**
- Page output is generated ahead of a request.
- Useful for content that does not need to be generated for every visitor.

**Dynamic Rendering:**
- Page output is generated when requested.
- Useful when the output depends on request-specific information.

**Client-Side Rendering:**
- The browser executes JavaScript to render or update UI.
- Useful for interactive parts of an application.

```text
          Rendering
              |
      -----------------
      |       |       |
   Static  Dynamic  Client-side
```

## 10. Data Fetching

Next.js allows data to be fetched on the server or in Client Components.

```text
Server Component             Client Component
      |                            |
 Fetch data                  Fetch data
      |                            |
 Render page                 Update state
      |                            |
 Send HTML                   Update UI
```

Server-side fetching can keep sensitive server logic away from the browser. Client-side fetching is useful when data depends on user interaction or needs to update after the page loads.

## 11. Navigation

Next.js provides client-side navigation through its `Link` component.

```text
User clicks Link
       |
Next.js navigation
       |
New route is loaded
       |
Page content updates
```

This allows navigation without performing a full browser page reload in typical client-side navigation.

## 12. Dynamic Routes

Dynamic routes use brackets in folder names to represent changing URL values.

```text
app/
 |
 └── users/
       |
       └── [id]/
            └── page.tsx
```

Examples:

```text
/users/12
/users/25
/users/100
```

The same page structure can handle different user IDs.

## 13. API Routes and Route Handlers

Next.js can expose backend endpoints using Route Handlers.

```text
Browser
   |
HTTP Request
   |
app/api/users/route.ts
   |
Server-side logic
   |
HTTP Response
```

Route Handlers can process methods such as GET, POST, PUT, and DELETE.

## 14. Middleware and Request Handling

Middleware can run before a request reaches its final destination.

It is useful for tasks such as redirects, request checks, and routing decisions.

```text
Browser Request
       |
   Middleware
       |
  Check request
       |
  -------------
  |           |
Continue    Redirect
  |
Next.js route
```

## 15. Environment Variables

Environment variables store configuration outside application source code.

```text
.env
  |
Next.js application
  |
Reads configuration
  |
Uses values where needed
```

Variables prefixed with `NEXT_PUBLIC_` can be exposed to the browser. Private environment variables should only be used in server-side code.

## Conclusion

Next.js builds on React by providing routing, rendering strategies, server-side capabilities, and application structure.

```text
React
  |
  + Components
  + State
  + UI
  |
Next.js
  |
  + Routing
  + Server Components
  + Rendering
  + Data Fetching
  + Navigation
```

Together, these features provide a framework for building complete web applications.