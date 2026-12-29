-- 日期按北京时间保存。时间戳采用 RFC 3339，变更版本保留到微秒。
CREATE TABLE IF NOT EXISTS work_item (
  id INTEGER PRIMARY KEY,
  work_day TEXT NOT NULL,
  source TEXT NOT NULL CHECK (source IN ('git','codex','manual')),
  source_key TEXT NOT NULL,
  project TEXT NOT NULL,
  subject TEXT NOT NULL,
  evidence TEXT NOT NULL CHECK (json_valid(evidence)),
  occurred_at TEXT NOT NULL,
  custom_subject TEXT,
  custom_project TEXT,
  included INTEGER NOT NULL DEFAULT 1 CHECK (included IN (0,1)),
  changed_at TEXT NOT NULL,
  mirror_of INTEGER,
  reviewed INTEGER NOT NULL DEFAULT 0,
  UNIQUE (source, source_key)
);
CREATE INDEX IF NOT EXISTS work_item_day_idx ON work_item(work_day,occurred_at,id);

CREATE TABLE IF NOT EXISTS day_sheet (
  work_day TEXT PRIMARY KEY,
  draft TEXT NOT NULL,
  edited TEXT,
  revision TEXT NOT NULL,
  edited_revision TEXT
);

CREATE TABLE IF NOT EXISTS report (
  id INTEGER PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('week','month','quarter','year')),
  period_start TEXT NOT NULL,
  period_end TEXT NOT NULL,
  body TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS report_period_idx ON report(kind,period_start,period_end,id DESC);

CREATE TABLE IF NOT EXISTS sync_state (
  name TEXT PRIMARY KEY,
  synced_at TEXT NOT NULL,
  result TEXT NOT NULL CHECK (json_valid(result))
);

CREATE VIEW IF NOT EXISTS report_material AS
 SELECT work_day,coalesce(custom_project,project) AS project,source,
        coalesce(custom_subject,subject) AS subject,occurred_at,id,evidence
 FROM work_item WHERE included;
PRAGMA user_version=1;
