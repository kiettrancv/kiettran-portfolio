# Phase 9 browser evidence

Captured from a local Go server in Edge 158 with an isolated synthetic portfolio. The screenshot widths and interaction checks are controlled by [the Phase 9 browser script](../../../tests/browser/phase9.mjs). The authenticated workload used its own temporary database and a generated fixture password. The separate running demonstration at port 18181 contains the starter synthetic portfolio.

| View | Captures |
| --- | --- |
| Homepage | [1440 px desktop](home-desktop.png) · [768 px tablet](home-tablet.png) · [390 px mobile](home-mobile.png) · [390 px dark](home-mobile-dark.png) |
| Project detail | [Existing synthetic case study](project-desktop.png) · [Case study with uploaded screenshot and diagram](project-uploaded-diagram.png) |
| CMS | [Desktop dashboard](admin-desktop.png) · [390 px module disclosure](admin-mobile-navigation.png) · [Import Studio](import-studio-desktop.png) |
| Import outcomes | [Extracted manual source](import/manual-extraction.png) · [Conflict review](import/structured-conflict.png) · [Rejection messages](import/rejected-formats.png) |

[Browser result groups](cms-results.json) · [Native runtime and restore measurements](native-runtime-audit.json) · [Lighthouse measurements](lighthouse-metrics.json) · [Audit findings](../../AUDIT.md)
