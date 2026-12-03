# Architecture decisions

## 001 · One Go application and SQLite

Use a modular HTTP application with embedded views and local SQLite WAL. This fits one editor and reduces operational requirements. A separate database and queue would add independent services and backups. Revisit if independent writers or more than one production instance become necessary.

## 002 · Typed records and immutable public copies

Share validate/edit/version behavior across portfolio types. Use stable identifiers with explicit kind-defined fields. Use a separately persisted published snapshot so partial edits or draft fields cannot leak through public queries. This adds storage and limits arbitrary querying on per-kind fields, but keeps publication and restore semantics consistent.

## 003 · Local-only initial import

Use a parser registry, structured field mapping and human review with no external data transfer by default. Keep any future AI client behind an adapter and separate, explicit per-request approval. Never grant import code implicit publication permission.

## 004 · Conservative media

Store files under random server-assigned names and authorize reads against references and visibility. Normalize raster images and reject uploaded SVG rather than maintaining an SVG sanitizer. Retain revision references and use an operator-controlled backup lifecycle.

## 005 · Production deployment stays under owner control

Prepare an immutable image workflow and documented host bootstrap. Keep infrastructure-specific addresses, credentials and deployment permissions out of source. Dry validation and local QA do not constitute authorization to mutate Nginx, DNS, Harbor, GitLab or the VPS.
