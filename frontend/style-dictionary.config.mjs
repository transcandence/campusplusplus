
function toKebabCase(value) {
  return value
    .replace(/([a-z0-9])([A-Z])/g, "$1-$2")
    .replace(/_/g, "-")
    .toLowerCase();
}

function tokenName(parts) {
  return `--${parts.map(toKebabCase).join("-")}`;
}

function formatValue(value) {
  if (Array.isArray(value)) {
    const colors = value.map(formatValue).join(", ");
    return `linear-gradient(135deg, ${colors})`;
  }

  if (typeof value === "string") {
    return value.replace(/\{([^}]+)\}/g, (_, reference) => {
      const referencePath = reference.split(".");
      return `var(${tokenName(referencePath)})`;
    });
  }

  return String(value);
}

function cssThemeFormat({ dictionary }) {
  const rootVariables = [];
  const darkVariables = [];

  for (const token of dictionary.allTokens) {
    const path = token.path;
    const value = formatValue(token.original.$value);

    if (path[0] === "themes" && path[1] === "dark") {
      const semanticPath = path.slice(2);

      darkVariables.push(
        `  ${tokenName(semanticPath)}: ${value};`
      );
    } else if (path[0] === "themes" && path[1] === "light") {
      const semanticPath = path.slice(2);

      rootVariables.push(
        `  ${tokenName(semanticPath)}: ${value};`
      );
    } else {
      rootVariables.push(
        `  ${tokenName(path)}: ${value};`
      );
    }
  }

  return `/*
 * GENERATED FILE.
 * Source: docs/design/tokens.json
 * Do not edit manually.
 */

:root {
${rootVariables.join("\n")}
}

.dark {
${darkVariables.join("\n")}
}
`;
}

export default {
  source: ["../docs/design/tokens.json"],

  hooks: {
    formats: {
      "css/theme": cssThemeFormat,
    },
  },

  platforms: {
    css: {
      transformGroup: "css",
      buildPath: "src/styles/generated/",

      files: [
        {
          destination: "tokens.css",
          format: "css/theme",
        },
      ],
    },
  },
};
