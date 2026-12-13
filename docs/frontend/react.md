# React Fundamentals

## 1. What is React?

React is a JavaScript library used to build user interfaces.

Instead of describing every step needed to update a page, we describe what the UI should look like. React handles the updates.

**The main idea:**

```text
Data changes → UI updates
```

## 2. Components

A component is a reusable piece of UI.

```text
Application
    |
    ├── Header
    |
    ├── MainContent
    |      ├── Profile
    |      └── Dashboard
    |
    └── Footer
```

Each component manages a specific part of the interface.

## 3. Component Composition

React applications are built by combining smaller components into larger ones.

```text
       Page
      /    \
  Header   Content
             |
          Profile
          /     \
       Avatar   Details
```

This makes interfaces easier to organize, reuse, and maintain.

## 4. JSX

JSX lets us describe UI using HTML-like syntax inside JavaScript.

It is transformed into JavaScript during the build process. The browser does not execute JSX directly.

```text
JSX → Build process → JavaScript → Browser
```

## 5. How React Reaches the Browser

The browser receives HTML, CSS, and JavaScript.

```text
        Next.js server
              |
        HTML + CSS + JS
              |
           Browser
          /   |    \
       HTML  CSS   JavaScript
        |     |        |
       DOM  Styling   React
```

The browser builds the page structure from HTML, applies CSS, and executes JavaScript.

## 6. The DOM

The DOM (Document Object Model) is the browser's representation of an HTML document as a tree.

```text
       document
           |
          html
         /    \
       head   body
                |
               div
              /   \
           h1     button
```

JavaScript can interact with this tree to change the page.

## 7. The Virtual DOM

React uses an internal representation of the UI to calculate what needs to change.

Conceptually:

```text
State changes
     |
New UI description
     |
React compares changes
     |
Updates necessary DOM parts
```

The Virtual DOM is a simplified way to understand this process. React's actual implementation uses its internal Fiber architecture.

## 8. Rendering and Re-rendering

Rendering means React executes a component to calculate its UI.

A re-render happens when relevant state, props, or context changes.

```text
State / Props change
        |
Component re-renders
        |
React calculates UI
        |
Commit necessary changes
        |
Browser displays result
```

A re-render does not necessarily mean the DOM changes.

## 9. Component Lifecycle

A component has three main lifecycle stages:

```text
       Mount
         |
       Update
         |
      Unmount
```

- **Mount:** The component is added to the page.
- **Update:** The component renders again when its data changes.
- **Unmount:** The component is removed from the page.

## 10. useState

`useState` lets a component remember information between renders.

```text
Initial state
     |
User interaction
     |
State setter called
     |
Re-render scheduled
     |
Updated UI
```

Changing state tells React that the UI may need to be updated.

## 11. useEffect

`useEffect` lets a component synchronize with external systems, such as APIs, subscriptions, or browser APIs.

```text
Component renders
       |
React commits UI
       |
Effect runs
       |
External system synchronized
```

An effect can also return a cleanup function, which runs before the effect runs again or when the component unmounts.

## 12. Context API

Context allows components to share information without passing props through every intermediate component.

```text
       Provider
       (shared value)
            |
       Parent
            |
        Child
            |
     Context Consumer
```

This helps avoid prop drilling.

## 13. Lists and Keys

React can render collections of elements.

Each item needs a stable, unique key among its siblings.

```text
Items
  |
  ├── Item (key: 1)
  ├── Item (key: 2)
  └── Item (key: 3)
```

Keys help React identify which items were added, removed, or changed.

## 14. Event Handling

Events represent user interactions, such as clicks, typing, and form submissions.

```text
User interaction
       |
React event handler
       |
Application logic
       |
State update
       |
Re-render
```

React provides a consistent event system for handling these interactions.

## 15. Hydration

Hydration connects React to HTML that was already rendered by the server.

The browser receives and displays the HTML first. Once JavaScript loads, React hydrates the existing markup to make it interactive.

```text
Server renders HTML
        |
Browser receives HTML
        |
Page becomes visible
        |
JavaScript loads
        |
React hydrates HTML
        |
Interactive page
```

Hydration reuses the existing HTML rather than creating the entire page again. The initial server and client output should match.

## Conclusion

React builds interfaces from components. State and props determine what those components display, and React manages the rendering process and necessary DOM updates.