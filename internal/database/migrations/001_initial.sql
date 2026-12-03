CREATE TABLE users (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  username TEXT NOT NULL UNIQUE,
  verifier TEXT NOT NULL,
  updated INTEGER NOT NULL
) STRICT;

CREATE TABLE sessions (
  digest BLOB PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  csrf TEXT NOT NULL,
  expires INTEGER NOT NULL
) STRICT;

CREATE INDEX sessions_expiry ON sessions(expires);

CREATE TABLE records (
  id INTEGER PRIMARY KEY,
  kind TEXT NOT NULL,
  slug TEXT NOT NULL,
  locale TEXT NOT NULL,
  title TEXT NOT NULL,
  position INTEGER NOT NULL,
  featured INTEGER NOT NULL CHECK (featured IN (0, 1)),
  enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
  archived INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
  version INTEGER NOT NULL CHECK (version > 0),
  payload TEXT NOT NULL CHECK (json_valid(payload)),
  created INTEGER NOT NULL,
  updated INTEGER NOT NULL,
  UNIQUE (kind, locale, slug)
) STRICT;

CREATE INDEX records_order ON records(kind, archived, position, id);

CREATE TABLE content_revisions (
  id INTEGER PRIMARY KEY,
  record_id INTEGER NOT NULL REFERENCES records(id),
  version INTEGER NOT NULL,
  reason TEXT NOT NULL,
  payload TEXT NOT NULL CHECK (json_valid(payload)),
  created INTEGER NOT NULL,
  UNIQUE (record_id, version)
) STRICT;

CREATE TABLE published_snapshots (
  record_id INTEGER PRIMARY KEY REFERENCES records(id),
  kind TEXT NOT NULL,
  slug TEXT NOT NULL,
  locale TEXT NOT NULL,
  position INTEGER NOT NULL,
  version INTEGER NOT NULL,
  payload TEXT NOT NULL CHECK (json_valid(payload)),
  published INTEGER NOT NULL,
  UNIQUE (kind, locale, slug)
) STRICT;

CREATE INDEX snapshots_order ON published_snapshots(kind, locale, position, record_id);

CREATE TABLE media_assets (
  id TEXT PRIMARY KEY,
  mime TEXT NOT NULL,
  title TEXT NOT NULL,
  alt TEXT NOT NULL DEFAULT '',
  caption TEXT NOT NULL DEFAULT '',
  size INTEGER NOT NULL CHECK(size > 0),
  width INTEGER NOT NULL DEFAULT 0,
  height INTEGER NOT NULL DEFAULT 0,
  public INTEGER NOT NULL DEFAULT 0 CHECK(public IN (0,1)),
  created INTEGER NOT NULL
) STRICT;

CREATE TABLE record_media (
  record_id INTEGER NOT NULL REFERENCES records(id),
  media_id TEXT NOT NULL REFERENCES media_assets(id),
  scope TEXT NOT NULL CHECK(scope IN ('draft','published','revision')),
  PRIMARY KEY(record_id,media_id,scope)
) STRICT;
CREATE INDEX media_usage ON record_media(media_id,scope);

CREATE TABLE record_links (
  record_id INTEGER NOT NULL REFERENCES records(id),
  related_id INTEGER NOT NULL REFERENCES records(id),
  field TEXT NOT NULL,
  PRIMARY KEY(record_id,related_id,field),
  CHECK(record_id <> related_id)
) STRICT;
CREATE INDEX record_links_related ON record_links(related_id);

CREATE TABLE audit_logs (
  id INTEGER PRIMARY KEY,
  action TEXT NOT NULL,
  target TEXT NOT NULL,
  created INTEGER NOT NULL
) STRICT;

CREATE INDEX audit_logs_created ON audit_logs(created DESC);
