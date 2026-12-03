# KietTran Portfolio CMS design specification

## Audience and art direction

Recruiters should find the professional role, location, strongest work, experience, resume and contact information in a short visit. Technical readers should be able to go directly from a work sample to its operating context, architecture and supporting evidence. The owner needs a compact editing surface with reliable feedback during draft, review and publication.

Use an editorial layout with warm mineral surfaces, charcoal type, evergreen controls, generous whitespace and a few restrained rules. Infrastructure photography and architecture images provide visual depth. Site-wide imagery is illustrative unless the owner supplies and verifies it. Label any illustrative image that could otherwise be interpreted as evidence. Employment, lab work, training and plans carry explicit, text-based context labels. Omit details that the owner has not published.

## Reference research

Opened all six requested references in the browser and followed the Minimal Gallery link to the live portfolio. Inspected live reference screenshots at desktop and mobile widths on December 3, 2026. The primary portfolio was viewed with 1440 × 900 and 390 × 844 viewport settings, including its hero, featured work and desktop contact area. Reference captures were used for inspection and kept out of distribution. Automated local Chromium could not resolve the external domains in the sandbox. The in-app browser provided the successful visual review.

| Reference | Observed | Application |
| --- | --- | --- |
| [Minimal Gallery and its desktop/mobile captures](https://minimal.gallery/ev-astapov/) and [live Astapov portfolio](https://astapable.com/) | A narrow top bar puts identity on the left, section links in the middle and actions on the right. One photographic cutout sits in extensive white space, with the name and concise intro aligned to the hero’s lower-left edge. Strong heavy sans headings and restrained metadata continue into a near edge-to-edge two-column work index. Covers hold the color and motion, and descriptions, discipline tags and titles sit below them. The last large area centers a brief invitation and contact buttons. Mobile retains one focal image, uses a menu control, and stacks work covers and metadata. Some covers use animated media, and the audio control is separate. | Give the homepage one intentional infrastructure subject, a compact editorial header, strong type and a work index with image-first hierarchy. Place the role and next actions higher for scanability. Use an original asymmetric feature area and a distinct evergreen contact treatment. |
| [VibePrompt](https://vibeprompts.dev/) | A categorized library separates navigation, surface, typography, calls to action and use case. The desktop sidebar becomes a menu on mobile, and the hero and example stack. | Specify each surface by content, geometry, state and breakpoint. Use predictable admin navigation and legible inline form guidance. |
| [21st.dev](https://21st.dev/) and [community library](https://21st.dev/community/components) | The hero groups one primary and one secondary action below a single heading. The catalog presents preview-centric cards, options for bento layouts, navigation, buttons and CTA components. The mobile landing page compresses navigation, simplifies the hero and preserves the primary action. | Borrow the hierarchy of a simple CTA pair and media-first project cards. Limit asymmetric grids to the featured-work composition. Use semantic HTML for controls, card links and compact navigation. |
| [Kinetics](https://kinetics.colorion.co/) | The CSS/React motion library showcases press, toggles, hover, loading, entry and expanded states. It pairs short feedback with easing and clear resting states. As controls stack on mobile, the examples remain recognizable. | Use quick, restrained feedback on interactive controls. Entrance effects execute once and leave content visible by default. CSS transitions and optional Web Animations API suffice for the requested behaviors. |
| [Liquid Glass Design](https://liquidglassdesign.com/) | Floating controls and small dropdowns visually separate from the underlying surface through rounded edges, border highlights and translucency. The gallery simplifies to a compact top bar and vertical cards on mobile. | Restrict optional backdrop blur to a narrow sticky navigation or an overlay. Start with an opaque high-contrast surface and enhance with supported CSS. |
| [Kitbitz](https://kitbitz.art/) | Hand-drawn, volume-like assets retain a clear outline against a busy backdrop and are still recognizable in mobile crops. The live site identifies SVG/PNG assets as available for commercial use under CC0. | Prefer a single silhouette and consistent lighting for any editorial image. Use project diagrams and original illustrative art in the initial design. Verify the license on any individual future download before vendoring. |

The implementations and brand assets of the references remain outside this project. Keep a source and license entry beside any third-party font or image shipped in the repository. Original inline icon paths use a consistent 24-pixel view box and rounded 1.5-pixel strokes. Decorative icons are hidden from assistive technology, and icon-only controls carry an accessible name.

## Foundation

| Token | Light | Dark | Purpose |
| --- | --- | --- | --- |
| `--color-background` | `#F7F7F2` | `#161A17` | Public page canvas |
| `--color-surface` | `#FFFFFF` | `#222823` | Controls and contained panels |
| `--color-text` | `#171B17` | `#EEF2ED` | Body and headlines |
| `--color-muted` | `#595F56` | `#ACB8AB` | Supporting information |
| `--color-border` | `#D9DDD4` | `#3B493F` | Decorative outlines and dividers |
| `--color-control` | `#737E73` | `#849485` | Interactive boundaries and input borders |
| `--color-accent` | `#276749` | `#9AD1AE` | Links and highlighted controls |
| `--color-on-accent` | `#FFFFFF` | `#15231B` | Text on accent buttons |
| `--color-highlight` | `#DDEBE2` | `#293F33` | Neutral evergreen tint and quiet selected states |
| `--color-danger` | `#9D352D` | `#FDA9A0` | Inline errors and destructive actions |

Use a self-hosted, SIL Open Font License sans with Vietnamese coverage. Inter is the initial candidate. Use a system sans fallback with similar metrics. Use a system monospace for shell commands, code and dense technical metadata. Retain case-sensitive spelling and native diacritics.

The implementation self-hosts the unmodified Inter variable Latin, Latin Extended and Vietnamese subsets supplied by Google Fonts, using matching Unicode ranges to load only the subsets needed on a page. Public code highlighting loads the vendored Prism bundle only when a rendered Markdown page contains a code fence. [Inter distribution](https://fonts.googleapis.com/css2?family=Inter:wght@400..750&display=swap) [SIL Open Font License 1.1](https://github.com/google/fonts/blob/main/ofl/inter/OFL.txt)

| Element | Size and line height | Treatment |
| --- | --- | --- |
| Home display title | `clamp(3.25rem, 8vw, 7.5rem)`, 0.94–1.02 | Weight 650–750, tracking −0.06em, allow wrap |
| Standard page title | `clamp(2.625rem, 5.5vw, 5.25rem)`, 1.02 | Weight 650–750, tracking −0.045em |
| Section title | `clamp(2rem, 4.2vw, 4rem)`, 1.06 | Weight 620–720, tracking −0.035em |
| Card or module title | 1.25–1.75rem, 1.2 | Weight 600–680 |
| Lead and body | 1.125–1.25rem and 1rem, 1.5–1.65 | 62–68ch reading measure |
| Controls and dates | 0.875–1rem, 1.4 | Weight 500–650 on selected or actionable text |
| Secondary metadata | 0.8125–0.875rem, 1.35 | Keep meaningful states at 0.875rem or larger |

Spacing steps are 4, 8, 12, 16, 24, 32, 48, 64, 96 and 128px equivalent in rem. Use container padding `clamp(1.25rem, 5vw, 4.5rem)` and a layout maximum near 1344px. Keep large public sections 56–112px apart according to viewport and content. At 48rem the work index can use two equal columns. At 64rem the hero can use a 6:5 split and the main header can show full navigation where the configured labels fit. With a single published project, use a single wide editorial cover. At 120rem center the content within the same maximum. Use 3–6px media corner rounding, 8–12px admin panels and button radius 8px or full rounding for small controls.

## Public layouts

| Surface | Structure and behavior |
| --- | --- |
| Header and navigation | Brand home link, configurable horizontal links, theme control, and one reachable resume or contact path. Set `aria-current="page"`. Narrow layouts may use a native disclosure with a succinct Menu label and a wrapping group of links. Maintain focus order from brand through navigation and theme. The first Tab reaches the main-content skip link. |
| Homepage | A two-column introduction places the semantic h1, role, lead, location and owner-approved availability beside one static infrastructure visual or published portrait. Use two clear actions linked to work and the resume. Below the hero, place a featured work index, then experience and skill highlights, then a contact area. The owner can adjust section labels, visibility and order. Small layouts stack the intro and hero image naturally. |
| Projects index | Lead with a page heading. Provide a category selection and a reset path via ordinary GET forms or links. Selected categories persist in the URL. The grid uses prominent 16:10 or 16:9 images, category/context, title and short description. Technology tags are text. The project title link has the accessible name. Secondary repository and demo links are separate controls. |
| Project detail | Place context, title, subtitle and summary above the cover. Render a project facts region and optional contents links, then structure sections around evidence, architecture, decisions and outcomes. Group brief metadata in a `dl`. Render long-form Markdown on a reading-width column. Allow wider figure treatments. Bracket any illustrative diagram with a visible caption and provide its operational explanation in text. Horizontal overflow is scoped to tables or code. |
| Experience and skills | Present employment as a semantic list with date and employer first on each entry and the role as the subheading. Use borders for timeline rhythm. Give skills concise context labels and links to published evidence. Sort according to CMS settings. |
| About, education and training | Use an editorial title and readable text. Parenthetical names and diacritics remain intact. Only show education fields and credential details marked visible by the owner. Training and certification entries use the correct label. |
| Resume | Use HTML sections for reading and print. Show an explicit download button when a current published PDF exists. Print CSS removes navigation and preserves legible black type and page-break behavior. |
| Contact and footer | Use one high-contrast heading, owner-approved direct contact links and availability if configured. Render contact controls as descriptive links. A slimmer footer uses identity, configured navigation, approved social links and a privacy link. |
| Notes, privacy and errors | Notes index and articles share the reading layout and appear only when enabled. The privacy page has a concise policy and timestamp if provided. The 404 page offers a direct return home and access to public navigation. |

Missing data should degrade visibly and honestly. With zero published projects, display a simple projects empty state. With no current resume, the resume route remains available and explains file availability. Omit unpublished contacts and hidden sections entirely. For an unconfigured content instance, generic public identity and explanatory copy may render without seeded biographical claims. Never use a synthesized portrait to represent the owner. Use a compressed raster hero image, control crop and size with the asset dimensions, and supply responsive sources when available. Lazy-load down-page images and reserve layout dimensions before load.

## Administration layouts

Use a desktop sidebar of approximately 13–15rem, a main content pane with 24–40px inset and a compact top utility row. The narrow layout converts module navigation to disclosure controls and uses stacked fields. Keep record identifiers and long values breakable. Dense data tables have captions or surrounding headings, visible filters, a clear primary action and scroll within the table’s own region. Empty, failed, disabled, pending and ready states use text, accessible icons and semantic color. Dashboard values come from the database.

| Surface | Interaction |
| --- | --- |
| Sign in | Center a narrow form with persistent labels, password autocomplete semantics, a descriptive submission label and one clearly readable error region. Focus the first actionable field or the error summary on validation failure. |
| Dashboard | Read from top to bottom as work status, quick actions, recent content activity and operational status. Include zero values when meaningful. Use repeated cells or simple bordered panels with concise labels. |
| Content list | Search, choose status and sort using GET controls when practical. Show title, publication status, last updated date and relevant actions. On narrow screens prioritize title and state. Confirm destructive actions with an explicit named action and record. |
| Record editor | Place validation summary before fields and inline errors beside their input. Group rich content, metadata, relationships and publication settings. Label draft save and publish as different actions. A 2-column editor/preview layout is optional and stacks below 64rem. Provide identical functionality when enhancement is unavailable. |
| Media library | Show thumbnail, title, alternative text, visibility and usage before delete. Respect historical references. Keep uploading and public visibility as distinct operations. |
| Import Studio | Show source/mode/retention choices, then per-change comparison with current value, proposed value, evidence and warnings. Desktop shows current and proposed in adjacent panes, mobile stacks them with explicit labels. Each row has a labeled acceptance control and editable proposed values. Group errors by file or record. Draft application creates an auditable result and points toward preview. |
| Reviews and revisions | Place version, author if tracked and date in the list. Show the draft/published state visibly. Announce successful restores and give the next relevant action. |

Published preview gets a clear administrator-only banner and shared public component styling. Form submission works with plain HTTP. Treat HTMX updates as progressive enhancements for precise HTML fragments, with a stable live region and predictable focus behavior. Use ordinary labels and description references so custom styling does not obscure input purpose. Use accessible inline destructive confirmations or a native dialog with keyboard handling and focus restoration. Use a panel that remains opaque in forced-colors mode.

## Motion, theme and interaction states

Use 120–160ms transitions for controls and 160–240ms for disclosures or overlays. Use `cubic-bezier(.2,.75,.28,1)` when a custom curve helps. Hover may change border color, button surface, link underline thickness or image scale up to 1.025. Pair hover treatments with focus states where relevant. Use opacity and a vertical offset of up to 8px for a single optional entrance, and leave content visible when enhanced scripts are disabled. `prefers-reduced-motion: reduce` removes transform effects and smooth scrolling. Keep sticky header and media compositing areas bounded.

CSS supplies `prefers-color-scheme` defaults and the matching browser color scheme. A small self-hosted script runs in the document head to apply a persisted explicit preference before first paint. The control supports System, Light and Dark, remains named in each state and catches unavailable storage access. With no JavaScript the CSS theme selection still follows the system. Provide an opaque header fallback and apply small-surface blur only behind a feature query.

Display a 2–3px visible focus outline with a clear offset. Design input, button and link states for default, hover, focus, pressed, selected, disabled, invalid, pending and success where they apply. Use tested text contrast of at least 4.5:1 for regular text, 3:1 for large text, and 3:1 for meaningful interactive boundaries. Aim for 44px touch hit areas across public navigation and admin forms. Maintain a readable visual order at 200% zoom. Permit keyboard activation and dismissal of any overlay, with focus returned to the invoking control.

## Visual QA

Capture the homepage at 375, 390, 768, 1024, 1440 and 1920 CSS pixels. Capture a case study, dashboard, edit form, import comparison, empty/error views and expanded mobile navigation. At minimum, inspect representative light and dark captures and test reduced motion. Include long titles and populated fixtures in an isolated QA database, using synthetic content when owner approval is absent. Verify image loading, title wrapping, document height, overscroll, visible focus, backdrop fallbacks and contrast. Record viewport, browser version, theme and fixture state alongside the resulting application screenshots.

## Bundled editorial imagery

The built-in image generation tool created the server rack illustration. The optimized derivatives are `internal/public/assets/rack-440.webp`, `rack-850.webp`, and `social.jpg`. The visible hero caption identifies the visual as an illustration. The original project cover illustrations are inline SVG. Published uploads can replace these covers and the hero image through managed media.

Image prompt used for the bundled rack illustration

> Create a single approximately square right-side editorial hero image for a Linux system engineering portfolio. Show a believable miniature half-height server stack from a three-quarter front angle with its right side visible. Six stacked charcoal rack units have perforated ventilation faces, black fasteners, subtle green diagnostic lights, and neatly routed olive Ethernet cables. Place the rack on a low, weathered aluminum base with a soft grounded shadow. Use warm overhead studio light, a matte off-white backdrop, and restrained charcoal, sandstone and evergreen colors. Keep the subject centered and entirely in the frame with breathing room. Use realistic technical still-life photography with subtle analog grain. Exclude words, logos, people, screens, neon, and borders.
