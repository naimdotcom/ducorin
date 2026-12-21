# Custom themes

A theme is one JSON file, like an agent add-on. Put it in Ducorin's themes folder on the computer:

- macOS: `~/Library/Application Support/Ducorin/themes/`
- Windows: `%APPDATA%\Ducorin\themes\`

Then open **Settings → Appearance → More themes** on any device and tap **Reload**. Your theme shows under
**Your themes**; a file with a mistake shows the reason there instead.

```json
{
  "format": 1,
  "id": "ocean",
  "name": "Ocean",
  "base": "dark",
  "colors": {
    "background": "#0d1620",
    "accent": "#4cc2ff"
  }
}
```

| Field    | Meaning |
|----------|---------|
| `format` | Always `1`. |
| `id`     | Lowercase letters, digits and dashes. Unique across your theme files. |
| `name`   | Shown in Settings. |
| `base`   | `"dark"` or `"light"`. Any color you leave out comes from Ember Dark or Ember Light. |
| `colors` | Color names (below) to values: `#rgb`, `#rrggbb`, `#rrggbbaa`, `rgb(...)`, `hsl(...)`, `oklch(...)` or a named color. |

A full example is in [themes/ocean.json](themes/ocean.json).

## Color names

- Surfaces: `background`, `surface`, `surface-2`, `surface-3`, `tool-background`, `code-background`,
  `inline-code`, `input-background`, `hover`, `border`, `border-strong`
- Text: `foreground`, `strong`, `muted`, `faint`, `link`
- Accent: `accent`, `accent-soft`, `accent-line`, `button`, `button-text`, `permission`, `command`
- Status: `ok`, `ok-soft`, `error`, `error-soft`, `error-border`, `warning`
- Diffs: `diff-added`, `diff-removed`, `diff-added-text`, `diff-removed-text`
- Code: `syntax-keyword`, `syntax-string`, `syntax-number`, `syntax-comment`, `syntax-function`,
  `syntax-type`, `syntax-variable`, `syntax-meta`

The choice of theme is saved on each device, so your phone and your Mac can use different themes.
