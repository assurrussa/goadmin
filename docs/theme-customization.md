# Admin presentation: themes, shells and shared controls

The default presentation and build-time packs share page logic and interaction
behavior. Packs can replace the admin/auth shells and style documented component
parts; they do not replace business pages, authorization or runtime services.
Ocean 2.0 is the default visual design for the sidebar and topbar layouts. It
pairs cool light surfaces with deep blue dark cards, responsive page titles and
a subtle gradient on the inherited canvas. The default Ocean accent runs from
sky blue (`#38BDF8`) to navy (`#1E3A8A`). Primary actions use the gradient.
Links and focus rings use a single readable accent. The header has a fine lower
edge and floating menus use subtle elevation.

## Account settings and installation branding

Core profile settings now include Interface, Account, Security and a
permission-gated Admin Branding section. Interface changes apply immediately and
autosave per administrator; conflicts retain the local draft for explicit
resolution. The header's theme and locale controls use the same account state.
The system theme choice follows the current device's operating-system setting.
Anonymous device preferences remain separate from authenticated accounts. Both
admin and auth headers use one button that cycles System → Light → Dark → System.
Its icon and localized tooltip identify the selected preference; System remains
selected while the effective operating-system theme changes.

Settings use a grouped desktop sidebar and a compact mobile section selector.
Personal settings and installation-wide branding remain distinct. Branding groups
name, colors, per-mode links/background and logos with isolated light/dark previews
and one Apply operation. Choosing a scheme fills the existing color fields for
both modes. The editor compares the draft with saved colors and can undo a scheme
selection. Reopening the editor shows the saved color values. Recent picker
swatches stay in the current browser.
An unfinished gradient keeps its selected mode and both color drafts during
conflict refresh and same-user recovery. Clearing its second input does not
silently switch the editor to Solid; complete the color or choose Solid explicitly.

Default density leaves the chosen pack's geometry intact. Compact/comfortable
choices set the documented shared size tokens at runtime; small or coarse-pointer
devices retain 44px shared interaction targets. Existing explicit component
classes remain authoritative. A user's density choice does not switch sidebar
and topbar: presentation packs are still selected at build time.

Admin Branding supports a name, a custom six-digit HEX accent and an optional
second HEX stop for a 135-degree gradient, plus two optional
logos for light/dark backgrounds. An accent is converted to readable theme
variants; status/error colors and fonts retain their existing semantics.
Preview is local until Apply. Project appearance restores the host's palette.
When the project uses the stock light and dark accent tokens, this selects
Ocean, including in hosts that add their own pages or fields. A host that
supplies its own accent or fill keeps its styling. A saved solid or two-color
accent overrides the project choice. Resetting the color stores empty stops.
Input logos must be PNG/JPEG, at most 512 KiB and 1024x1024 each; published images are
normalized PNG. The brand appears in the existing admin/auth brand slots.
Custom packs should render that slot to receive the configured content.
With Ocean or a saved two-color gradient, built-in headers and auth shells also use a
restrained decorative background. Working surfaces stay neutral. DataGrid rows
use uniform opaque brand tints for hover and selection, including sticky cells;
selection takes priority over hover. Their cells do not repeat the gradient.

The new JSON companions are `GET/PATCH /auth/profile/appearance` and
`GET/PUT /auth/branding`. Current session identity owns personal documents; the
branding editor uses `branding:read` and `branding:update`. Native CSRF and role
preview restrictions remain in effect. These routes require no optional module
and introduce no supported Go package. Their storage is installed by the normal
`migrations.Migrate` call.

Project appearance follows the compiled light and dark host accent tokens, including
active media queries. If an active stylesheet cannot be inspected, the host CSS
keeps control of the live accent. Host CSS can still
override explicit component classes; arbitrary host overrides need their own
contrast and responsive checks. Standalone error documents retain their
independent neutral fallback and anonymous device theme.

## Project-owned CSS

Add a local stylesheet to your existing admin extension source root and import it
from an `extensions/theme.ts` module. A CSS-only module may export an empty default
object using the existing optional `AdminExtension` contract:

```ts
import '../theme.css'
export default {}
```

The existing extension registry eagerly imports the module and its CSS. CSS-only customization needs no theme declaration, runtime CSS editor, CDN,
relaxed CSP or additional environment variable.
Light/dark selection remains the user's existing preference; host branding is
independent of that choice. Use `:root.dark` and
`:root[data-theme-mode='dark']` for dark-only overrides.

## Links and the page background

Branding can set ordinary link text and the admin/auth canvas separately for light
and dark mode. The primary button, focus outline, status and row selection retain
their accent. Use the editor to preview both modes on a page heading, a card, a
link and a selected row. Apply publishes the complete draft. Reset links or
background changes only that group in the draft. A hover underline marks links
even when their color stays the same.

A CSS-only extension or Presentation Pack can provide operator-overridable defaults:

```css
:root {
  --goadmin-project-link-color: #24508e;
  --goadmin-project-canvas-bg: #f4f6fa;
}
:root.dark {
  --goadmin-project-link-color: #a9c8ff;
  --goadmin-project-canvas-bg: #161b24;
}
```

To fix a role in host CSS, set the final `--goadmin-link-color`,
`--goadmin-link-hover-color`, `--goadmin-canvas-bg` or `--goadmin-canvas-image`.
A host can also provide a default image with `--goadmin-project-canvas-image`.
Inheriting a link color uses the effective primary color. Custom pages can apply
`goadmin-link` to semantic text links and use the existing shell canvas.

On GET the branding payload includes `linkColor: {light, dark}` (six-digit HEX
or empty for inheritance) and `canvasBackground: {light, dark}`. Each background
has `mode`, `color` and `colorEnd`. Inherit requires two empty colors, solid one
HEX and an empty end, and gradient two HEX colors (135° in sRGB). On PUT use the
same field names alongside the current version and existing branding fields.
Omitted groups retain their saved values. Each submitted group must have both
modes. Null, partial objects and arbitrary CSS are invalid. A global reset on the
new server clears both groups. Old recovery drafts preserve the server's new
fields. The v0.33.0 server only writes its original columns, including on reset;
rolling back the application and bundle preserves the newer color columns.

## Full color palettes

Ocean, Graphite, Emerald, Violet, and Mono set the light and dark neutral
surfaces used across the admin and sign-in shells. Choosing a palette also
fills the existing accent, link, and canvas fields. These fields remain
editable. Resetting one field retains the selected palette. Resetting all
colors returns to the project's colors and keeps the brand name and logos.

The branding document publishes `paletteId`. It accepts `ocean`, `graphite`,
`emerald`, `violet`, `mono`, or the empty string for project inheritance.
A normal PUT that omits the ID preserves it. Explicit null and unknown IDs
are invalid. A full reset clears the ID in the same versioned write as the
other branding fields.

Upgrading preserves the current appearance until someone explicitly chooses
a palette. Existing host color roles and documented component overrides retain
priority. The preview resolves the same roles in both modes, including colors
for floating dialogs and menus. To roll back to v0.36.0, deploy its server and
UI together and retain the expanded database schema. The old server preserves
the stored ID, even during a reset. After upgrading again the ID restores the
base palette, while the known color fields cleared by the old reset stay clear.

## Shell variables

| Variable | Default | Shared use |
| --- | --- | --- |
| `--goadmin-header-height` | `68px` | Header and sidebar logo row, including border |
| `--goadmin-sidebar-width` | `16rem` | Expanded/mobile sidebar and desktop content offset |
| `--goadmin-sidebar-collapsed-width` | `5rem` | Collapsed desktop sidebar and content offset |
| `--goadmin-record-max-width` | `52rem` | Short record forms and detail cards |
| `--goadmin-content-max-width` | `80rem` | Header row and main content |
| `--goadmin-menu-radius` | Control radius, then `4px` | Profile dropdown trigger; an explicit menu override takes priority |
| `--goadmin-header-shadow` | `0 1px 0 #183c6410` | Header shadow |
| `--goadmin-sidebar-shadow` | `none` | Sidebar shadow |

Override the documented shell shadow variables to adjust elevation.
Floating-menu elevation remains independent. Existing
utility classes and internal fallback variable names are not a stable customization
API.

Existing color/font variables are reused: `--hue-primary`,
`--saturation-primary`, `--hue-neutral`, `--font-sans`, and semantic `--color-*`
values. Keep status/error distinctions and visible focus. Size values must be
valid CSS lengths and allow both languages, controls and mobile navigation to
fit. Custom colors are not automatically contrast-certified.

## Stage two: shared controls and cards

| Variable | Default |
| --- | --- |
| `--goadmin-control-height-xs` | `1.75rem` (28px) |
| `--goadmin-control-height-sm` | `2rem` (32px) |
| `--goadmin-control-height` | `2.25rem` (36px), md/default and default icons |
| `--goadmin-control-height-lg` | `2.5rem` (40px) |
| `--goadmin-control-height-xl` | `2.75rem` (44px), AppButton xl |
| `--goadmin-control-radius` | `4px` for buttons; other controls retain their `--radius-md` fallback |
| `--goadmin-control-radius-xs` | `0.25rem` (4px), xs buttons |
| `--goadmin-textarea-min-height` | `60px` |
| `--goadmin-card-radius` | Existing `--radius-xl` (currently 16px), then `0.75rem` |
| `--goadmin-card-padding` | `1.5rem` (24px) |

The original dimension contract applies to shared `Button`/`AppButton`, `Input`/`AppInput`/
`FormInput`, `Textarea`, `SelectTrigger`, `Card`/`AppCard`, and
`CardHeader`/`CardContent`/`CardFooter`. These size tokens do not automatically resize handwritten HTML controls or
page-specific layouts. The shared interaction defaults below also cover native
controls, independently of these dimension tokens. Heights do not change font size,
horizontal padding, colors, shadows, error/readonly/disabled states or transitions.

FormInput icon/loading rows follow its selected sm/md/lg height. Icon buttons stay
square. `AppButton rounded=true` remains a pill; explicit class overrides retain
priority through the existing `cn`/Tailwind merge behavior. CardContent/Footer keep
zero top padding, unless an explicit host class overrides it. Default controls
use 8px corners and cards use 16px corners. The documented `--goadmin-*` radius variables and explicit
classes retain priority over these defaults.

## Opt-in example

[`resources/examples/theme-shell/extension.json`](../resources/examples/theme-shell/extension.json)
is a complete source manifest with a verified source fingerprint. Its module
imports only local CSS, demonstrates `72px`/`18rem`/`5rem`/`76rem` geometry,
profile-trigger radius/shadows, branding hue/font and stage-two control/card
overrides. It is not enabled in the
default build.

Add this manifest to the same existing `VITE_ADMIN_EXTENSION_MANIFESTS` input used
for project extensions, for example from `resources/`:

```sh
VITE_ADMIN_EXTENSION_MANIFESTS=examples/theme-shell/extension.json npm run build-only
```

This opt-in build replaces the chosen output bundle; keep a host's other manifests
in its normal manifest list. Recompute the source fingerprint with
`scripts/materialize-admin-extensions.cjs` after editing the example's source,
using its existing `fingerprintSource(sourceRoot)` function. Do not copy a stale
fingerprint or edit the generated bundle directly.

This CSS-only example does not select a shell pack. It adds no runtime preset
switcher, database setting or automatic consumer update.

## Stage three: optional density presets

Two local CSS presets use only the documented shell/control variables:

- [Compact](../resources/examples/theme-compact/extension.json): 64px header,
  15rem sidebar, 32px default controls, 16px card padding, tighter corners.
- [Comfortable](../resources/examples/theme-comfortable/extension.json): 72px header,
  17rem sidebar, 44px default controls, 28px card padding, softer corners.

Both preserve the existing semantic colors, focus styles, light/dark preference,
fonts and behavior. Neither is enabled by default. Without either manifest,
existing styling remains unchanged. On viewports below 768px or coarse-pointer
devices, shared controls have at least 44px height and card padding is 16px.
This is not a claim that every custom control has a 44px touch target.

Choose one preset manifest in your existing extension manifest list:

```sh
VITE_ADMIN_EXTENSION_MANIFESTS=examples/theme-compact/extension.json npm run build-only
# Or choose examples/theme-comfortable/extension.json instead.
```

Preserve your project's other extension manifests. Do not combine both density
presets or the earlier theme-shell example: their root variables overlap and
CSS import order is not a preset-selection contract. To customize, copy the
chosen example to your project's extension source, edit the CSS and regenerate
its source fingerprint. Standard styling is restored by removing the preset
manifest and rebuilding. Existing explicit component class overrides still win.

These are build-time examples, not a runtime theme selector or profile setting.
They do not change AuthHub/NotifyHub dependencies or deploy a consumer. Handwritten
controls and page-specific layouts remain outside the shared-component contract.

## Optional branding example

[Branding](../resources/examples/theme-brand/extension.json) adds a local system
font and blue primary/focus colors, with explicit light/dark foreground pairs.
It is not enabled by default and does not override density or status colors.
The example's primary text pairs meet 4.5:1 contrast; validate other color
combinations in your own screens when adapting the palette.

Compose it with one density preset through the existing manifest list, from
`resources/` (use `;` instead of `:` as the list separator on Windows):

```sh
VITE_ADMIN_EXTENSION_MANIFESTS=examples/theme-compact/extension.json:examples/theme-brand/extension.json npm run build-only
```

Keep other project manifests in the list. Do not combine compact and comfortable
or theme-shell. Copy the branding source into your project to customize it,
regenerate its fingerprint as above, and rebuild. Remove the branding manifest
and rebuild to restore the default palette. Light/dark preference remains under
the existing theme controls.

For a UI-only preview using the existing synthetic layout fixture, run
`GOADMIN_FIXTURE_BRANDING=1 node scripts/ui-browser-fixture.mjs` from `resources/`
and open `http://127.0.0.1:8766/__ui`. It displays the compact/branding examples
with shared Input and Button controls; use the header's existing theme toggle.


## Build-time presentation packs

Use the existing source-manifest mechanism to select one pack. In an extension
entry, `themeModule` is a POSIX path relative to `sourceRoot`, for example
`extensions/theme.ts`. It must name an existing `.ts` file under `extensions/`;
absolute paths, traversal, backslashes, declarations and symlinks are rejected.
The materializer rejects multiple selected packs before replacing generated output.
No selection uses the built-in design. The runtime bundle manifest retains its
version-1 shape; `themeModule` is source-build metadata.

The selected module exports an ordinary `AdminExtension`:

```ts
import type { AdminExtension } from '@admin-core/extensions'
import { defineAdminTheme } from '@admin-core/presentation'
import AdminShell from '../AdminShell.vue'
import AuthShell from '../AuthShell.vue'
import '../theme.css'

export default {
  theme: defineAdminTheme({
    id: 'my-project.presentation',
    apiVersion: 1,
    adminShell: AdminShell,
    authShell: AuthShell,
  }),
} satisfies AdminExtension
```

`adminShell` and `authShell` are independently optional. Omit either to reuse its
standard shell. The facade exports `DefaultAdminShell`, `DefaultAuthShell`,
`AdminThemePack`, the shell component/props/slots types and `defineAdminTheme`.
Use the helper and the resource type-check gate: a shell cannot require extra
host data that the core does not supply. At bootstrap the selected export, ID
and API version are validated. A `theme` export without a matching `themeModule`
declaration is rejected rather than silently competing with another import.

An admin shell uses `defineProps<AdminShellProps>()` and
`defineSlots<AdminShellSlots>()`. The core supplies `collapsed` and these slots:

- `header`: the complete standard header, for shells retaining that arrangement;
- `brand`, `navigationToggle`, `utilities`, `account`: independently placeable
  standard controls for other header arrangements;
- `navigation`: call with `orientation: 'vertical' | 'horizontal'` and an optional
  `collapsed` boolean; both presentations use the same server-supplied menu;
- `mobileNavigation`: the complete core-owned mobile drawer;
- `breadcrumbs` and `default`: breadcrumbs and the unchanged page.

Render `mobileNavigation` once. Choose either `header` or the individual header
slots, so controls are not duplicated. Horizontal navigation retains nested and
parent links through accessible dropdowns; its section row scrolls when long.
On narrow screens use `navigationToggle` and `mobileNavigation`. The sidebar's
collapse preference remains stored when a horizontal shell ignores it.

An auth shell uses `AuthShellProps` (optional root `class`) and `AuthShellSlots`:
`brand`, `utilities`, `title`, optional `subtitle`, `default` and optional `footer`.
Existing login/provider, MFA, recovery and registration forms keep their slots
and handlers. Explicit host page layouts remain authoritative.

Neither shell starts services. The application frame owns flash subscriptions,
notifications and the capability-gated upload queue. Mobile navigation owns its
inert state, scroll lock, focus loop, Escape/navigation/breakpoint closing and
focus restoration. Authentication and WebSocket ownership stay in bootstrap.
Dialogs keep their existing Reka lifecycle. A shell must not recreate these
services or copy their controllers.

### Create and verify a pack

Copy the [topbar reference](../resources/examples/theme-topbar/extension.json) into
your own extension source, change its ID, shells and CSS, regenerate its source
fingerprint and include its manifest with the project's other manifests. From
`resources/`, the checked-in reference builds with:

```sh
VITE_ADMIN_EXTENSION_MANIFESTS=examples/theme-topbar/extension.json npm run build-only
```

This replaces the selected output bundle; preserve the project's other extension
manifests. Rebuild and embed the matching client as described in
[embedding-client.md](embedding-client.md). There is no runtime design picker.
Light/dark remains independent of the pack ID. CSS-only density/branding manifests
continue to work without declaring a theme. When composing CSS that writes the
same variables as a pack, explicitly own those overrides in the host stylesheet;
CSS import order is not a selection contract.

The topbar/split-auth pack is a reference, not a second product design. It changes
accent and geometry, uses both shell points and includes no copies of working
pages. The [component catalog and browser fixture](presentation-demo.md) exercise
actual source-manifest selection. Type-check, test and visually inspect a custom
pack in both modes/languages and on desktop/mobile before adopting it.

For real-backend acceptance of the standard and reference packs, use the
[starter smoke command](../examples/starter/README.md#compare-presentation-packs-on-a-real-backend).
It exercises the existing authenticated pages, profile writes, restricted
permissions and upload/realtime lifecycle with isolated PostgreSQL instances.
The synthetic presentation fixture remains useful for the larger visual matrix;
it does not submit real forms.

## Component styling and interaction contract

Stable `data-ui` families are `button`, `input`, `textarea`, `select`, `checkbox`,
`card`, `tabs`, `badge`, `status`, `dialog`, `dropdown-menu`, `table` and `datagrid`.
Use `data-part` to address an actual part, for example
`[data-ui='button'][data-part='root']`, `[data-ui='tabs'][data-part='trigger']`,
`[data-ui='dialog'][data-part='content']` or
`[data-ui='datagrid'][data-part='sort']`. Composite parts follow their component
names: root/header/content/footer/title/description, list/trigger/item/value,
overlay/close and table header/body/row/head/cell/empty. Select and dropdown also
expose their group, separator, scrolling and nested-menu parts. Hooks identify
presentation surfaces; existing `aria-*` and Reka `data-state` attributes identify
interaction states. Internal utility classes are not a supported selector API.

Additional optional CSS variables use the existing semantic values as fallbacks:

- `--goadmin-control-bg`, `--goadmin-control-border`;
- `--goadmin-card-bg`, `--goadmin-card-text`, `--goadmin-card-border`;
- `--goadmin-menu-bg`, `--goadmin-menu-text`, `--goadmin-menu-border`,
  `--goadmin-menu-content-radius`, `--goadmin-menu-shadow`;
- `--goadmin-dialog-bg`, `--goadmin-dialog-text`, `--goadmin-dialog-border`,
  `--goadmin-dialog-radius`, `--goadmin-dialog-padding`,
  `--goadmin-dialog-shadow`, `--goadmin-dialog-overlay`;
- `--goadmin-table-header-bg`, `--goadmin-table-row-hover`;
- `--goadmin-control-hover-brightness` (0.97) and
  `--goadmin-control-active-brightness` (0.94).

Apply pack rules in a low-priority CSS layer such as `@layer components`, scoped
to `html[data-admin-theme='your-pack-id']`, so explicit host utility classes keep
priority. Preserve semantic errors/statuses and visible focus. Controls use
pointer cursors for available actions, text cursors for text entry, and disabled
or busy cursors for unavailable actions. Native disabled and shared button/link
activation guards remain core behavior; visual CSS is not an authorization gate.
Custom CSS can invalidate contrast, focus or geometry, so passing type checks does
not certify a custom theme's accessibility.

Standalone HTML errors deliberately keep their shared neutral light/dark styling
and remain readable without the Vue bundle or pack CSS. Public-site components,
arbitrary page replacement and a runtime component registry are outside this API.

### Two-color accent

The branding editor offers project appearance, a solid color and a gradient.
Selecting gradient starts with two distinct stops. Each stop has a
native color picker and HEX input. Apply publishes both original colors in one
CAS/audited update. Reset color clears both without discarding name/logo edits.
Primary buttons and active pagination use the gradient; active navigation and
selected rows use its soft form. Semantic status colors, links, borders and
keyboard focus keep solid colors. Light/dark previews use the same contrast
adaptation as the applied interface.
Active navigation and settings tabs use a separate solid foreground that accounts
for the final translucent background and hover surface. This also applies to the
built-in palette when no custom accent is saved; primary and focus tokens remain
independent. After building resources, `node scripts/starter-smoke/selection-contrast.mjs`
checks actual Chromium paint in both packs and themes, including opposing hues.

`accentColorEnd` is empty for solid mode. A legacy PUT omitting it retains the
current end; an explicit empty string disables the gradient. An empty start
clears both. Both stops are validated as six-digit HEX. Recovery stores the pair
and baseline atomically under the existing 30-minute, same-owner checks. A
newer server version still requires explicit conflict resolution and manual Apply.
