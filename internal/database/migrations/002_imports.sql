CREATE TABLE import_jobs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  mode TEXT NOT NULL CHECK (mode IN ('manual','structured')),
  status TEXT NOT NULL CHECK (status IN ('processing','review','applied','cancelled','failed')),
  created INTEGER NOT NULL,
  updated INTEGER NOT NULL
) STRICT;

CREATE INDEX import_jobs_status ON import_jobs(status, updated);

CREATE TABLE import_sources (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_id INTEGER NOT NULL REFERENCES import_jobs(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  storage_key TEXT NOT NULL DEFAULT '',
  extracted TEXT NOT NULL DEFAULT '',
  problem TEXT NOT NULL DEFAULT '',
  created INTEGER NOT NULL
) STRICT;

CREATE INDEX import_sources_job ON import_sources(job_id);
CREATE UNIQUE INDEX import_sources_storage ON import_sources(storage_key) WHERE storage_key <> '';

CREATE TABLE import_changes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_id INTEGER NOT NULL REFERENCES import_jobs(id) ON DELETE CASCADE,
  source_id INTEGER NOT NULL REFERENCES import_sources(id) ON DELETE CASCADE,
  state TEXT NOT NULL CHECK (state IN ('new','update','duplicate','conflict','applied','rejected')),
  proposal TEXT NOT NULL CHECK (json_valid(proposal)),
  current_record TEXT NOT NULL CHECK (json_valid(current_record)),
  proposed_record TEXT NOT NULL CHECK (json_valid(proposed_record)),
  warning TEXT NOT NULL DEFAULT '',
  evidence TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX import_changes_job ON import_changes(job_id);
