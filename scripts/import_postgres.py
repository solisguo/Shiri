#!/usr/bin/env python3
"""One-time, read-only import from the original local Shiri PostgreSQL database."""
import argparse
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import tempfile

COLUMNS = {
    "work_item": ["id", "work_day", "source", "source_key", "project", "subject", "evidence",
                  "occurred_at", "custom_subject", "custom_project", "included", "changed_at",
                  "mirror_of", "reviewed"],
    "day_sheet": ["work_day", "draft", "edited", "revision", "edited_revision"],
    "report": ["id", "kind", "period_start", "period_end", "body", "created_at"],
    "sync_state": ["name", "synced_at", "result"],
}


def snapshot():
    statements = ["BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY",
                  "SET LOCAL TIME ZONE 'Asia/Shanghai'"]
    for table, cols in COLUMNS.items():
        fields = ["extract(epoch from changed_at)::text" if name == "changed_at" else name
                  for name in cols]
        statements.append(f"SELECT json_build_array('{table}', {','.join(fields)}) "
                          f"FROM public.{table} ORDER BY {cols[0]}")
    statements.append("COMMIT")
    cmd = ["psql", "-XAtq", "-v", "ON_ERROR_STOP=1", "-h", "/tmp", "-p", "5432", "-d", "shiri",
           "-c", ";".join(statements)]
    data = {name: [] for name in COLUMNS}
    for line in subprocess.check_output(cmd, env={**os.environ, "PGCLIENTENCODING": "UTF8"}).splitlines():
        name, *row = json.loads(line)
        for column in ("evidence", "result"):
            if column not in COLUMNS[name]:
                continue
            index = COLUMNS[name].index(column)
            value = row[index]
            if column == "evidence":
                order = ("repo", "ref", "title", "lines", "merge")
                value = {k: value[k] for k in (*order, *value) if k in value}
            raw = json.dumps(value, ensure_ascii=False, separators=(",", ":"))
            for char in "<>&\u2028\u2029":
                raw = raw.replace(char, f"\\u{ord(char):04x}")
            row[index] = raw
        data[name].append(tuple(row))
    return data


def migrate(destination):
    if destination.exists():
        raise SystemExit(f"拒绝覆盖已有数据库 {destination}")
    data = snapshot()
    destination.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=destination.parent) as temp:
        staging = Path(temp) / "import.sqlite"
        db = sqlite3.connect(staging)
        try:
            schema = Path(__file__).resolve().parents[1] / "schema.sql"
            db.executescript(schema.read_text(encoding="utf-8"))
            with db:
                for table, columns in COLUMNS.items():
                    names = ",".join(columns)
                    bind = ",".join("?" for _ in columns)
                    db.executemany(f"INSERT INTO {table} ({names}) VALUES ({bind})", data[table])
                    copied = db.execute(f"SELECT {names} FROM {table} ORDER BY {columns[0]}").fetchall()
                    if copied != data[table]:
                        raise ValueError(f"{table} 校验失败")
                    print(f"{table}  {len(copied)} 行逐字段一致")
                if db.execute("PRAGMA integrity_check").fetchall() != [("ok",)]:
                    raise ValueError("SQLite 完整性检查失败")
        finally:
            db.close()
        staging.chmod(0o600)
        # Same filesystem, exclusive creation. Never overwrite a database created during import.
        os.link(staging, destination)


if __name__ == "__main__":
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("output", type=Path, help="new SQLite database path")
    migrate(args.parse_args().output)
