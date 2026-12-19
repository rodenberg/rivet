# Plugins

A plugin is a folder with a `plugin.json` file. It can add themes, stylesheets,
status bar items and commands to Rivet. It runs no code: everything it does is
declared in the manifest. This is version 1 of Overdrive's plugin format, and
the only version Rivet reads.

## Where plugins live

Each plugin is one folder in the `plugins` folder of the app data:

```
~/Library/Application Support/rivet/plugins/<identifier>/plugin.json
```

If `RIVET_DATA_DIRECTORY` is set, the folder is `plugins/` under it instead.
Settings > Plugins shows the path and has a "Show in Finder" button.

To install a plugin, copy its folder in and click Reload on the same page (or
restart Rivet). To remove one, delete its folder. Folders whose name starts
with a dot are skipped.

## The manifest

```json
{
  "apiVersion": 1,
  "identifier": "midnight",
  "name": "Midnight",
  "version": "1.0.0",
  "description": "A dark theme and a link to the team docs.",
  "contributes": {
    "themeFiles": ["themes/midnight.json"],
    "stylesheets": ["styles/compact.css"],
    "statusBarItems": [
      { "identifier": "docs", "title": "Team docs", "icon": "bookOpen", "url": "https://example.com/docs" }
    ],
    "commands": [
      { "identifier": "settings", "title": "Open the settings", "command": "settings.open", "shortcut": "Mod+Alt+S" }
    ]
  }
}
```

- `apiVersion` must be `1`. A version 2 plugin (one with code) shows an error
  in the list and is not loaded.
- `identifier` and `name` are required. The identifier may only hold letters,
  digits, dots, dashes and underscores, and two plugins cannot share one.
- `version` and `description` are shown in the list.
- Paths in the manifest are relative to the plugin folder and cannot leave it.

A plugin with any error (bad JSON, a missing file, an invalid action) is listed
with the error and stays off until it is fixed.

## Contributions

| Key | What it adds |
|---|---|
| `themes` | Themes written inline, in the format below |
| `themeFiles` | Theme JSON files relative to the plugin folder |
| `stylesheets` | CSS files, at most 512 KiB each, added after Rivet's own styles |
| `statusBarItems` | Buttons on the right side of the status bar |
| `commands` | Entries in the command palette, grouped under the plugin name |

### Themes

Plugin themes show up in Settings > Appearance next to the bundled ones and the
files in the `themes` folder.

```json
{
  "identifier": "midnight",
  "name": "Midnight",
  "appearance": "dark",
  "tokens": { "--color-accent": "#7aa2f7", "--method-get": "#9ece6a" }
}
```

- `appearance` is `light` or `dark`. Anything the theme leaves out keeps the
  built-in value for that appearance.
- `tokens` override the CSS custom properties in `frontend/src/styles.css`,
  including the method colors (`--method-get`, `--method-post`, and so on).
  Names must start with `--` and values cannot contain `;`, `{` or `}`.

### Stylesheets

A stylesheet can restyle any part of the window. Prefer the custom properties
of `styles.css` and component element names such as `app-status-bar` or
`app-sidebar`, which change less often than class names. A stylesheet can load
remote resources with `@import` or `url()`, so only install plugins you trust.

### Status bar items and commands

Both are actions:

| Key | Content |
|---|---|
| `identifier`, `title` | Required. The title is the button text or the palette entry |
| `url` | An `http` or `https` page, opened in the browser |
| `command` | A Rivet command, such as `settings.open`, `cookies.open` or `environments.edit` (the palette lists them all) |
| `tooltip` | Optional text shown on hover |
| `icon` | Optional Rivet icon name, such as `globe`, `external` or `bookOpen`. An unknown name shows no icon |
| `shortcut` | Optional default shortcut for a command, such as `Mod+Alt+S` |

An action needs either a `url` or a `command`, not both. A plugin command is
registered as `plugin.<plugin identifier>.<identifier>`, and an action cannot
run another plugin command.

A shortcut needs `Mod` or `Control`, so a plugin cannot take keys you type in
an editor. A shortcut Rivet already uses is ignored. Like any command, a
plugin command can be rebound in Settings > Shortcuts.

## Turning a plugin off

Each plugin has a switch in Settings > Plugins. A disabled plugin stays in its
folder but adds nothing. The list of disabled plugins is kept in the
`plugins.disabled` setting.

## What is not supported

Rivet leaves out the parts of Overdrive's plugin system it has no use for:
version 2 plugins (background scripts, panels and permissions), agents,
context profiles, and installing from a git repository. Sandboxed code may come
later for custom auth modes, import formats, response viewers and code targets.
