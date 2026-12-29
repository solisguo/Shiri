use chrono::{Datelike, Days, Months, NaiveDate, Utc};
use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;

pub type Day = NaiveDate;
pub const KINDS: [(&str, &str); 4] = [
    ("week", "周报"),
    ("month", "月报"),
    ("quarter", "季报"),
    ("year", "年报"),
];
pub const LENGTHS: [(&str, &str); 3] = [("short", "精简"), ("standard", "标准"), ("long", "详细")];
pub const WEEKDAYS: [&str; 7] = ["一", "二", "三", "四", "五", "六", "日"];

pub fn today() -> Day {
    (Utc::now() + chrono::Duration::hours(8)).date_naive()
}
pub fn shift_day(day: Day, offset: i32) -> Day {
    if offset < 0 {
        day - Days::new((-offset) as u64)
    } else {
        day + Days::new(offset as u64)
    }
}
pub fn shift_month(day: Day, offset: i32) -> Day {
    if offset < 0 {
        day - Months::new((-offset) as u32)
    } else {
        day + Months::new(offset as u32)
    }
}
pub fn week_day(day: Day) -> &'static str {
    WEEKDAYS[day.weekday().num_days_from_monday() as usize]
}
pub fn display_date(day: Day) -> String {
    format!("{}月{}日", day.month(), day.day())
}
pub fn period(start: Day, end: Day) -> String {
    if start.year() == end.year() {
        format!(
            "{}年{}  –  {}",
            start.year(),
            display_date(start),
            display_date(end)
        )
    } else {
        format!(
            "{}年{}  –  {}年{}",
            start.year(),
            display_date(start),
            end.year(),
            display_date(end)
        )
    }
}
pub fn clock(instant: &str) -> &str {
    instant.get(11..16).unwrap_or("—")
}
pub fn kind_name(kind: &str) -> &'static str {
    KINDS
        .iter()
        .find(|(key, _)| key == &kind)
        .map_or("报告", |(_, s)| s)
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Page {
    Report,
    Records,
    Archive,
    Settings,
}
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Filter {
    All,
    Git,
    Codex,
    Manual,
    Excluded,
}
impl Filter {
    pub fn matches(self, entry: &Entry) -> bool {
        match self {
            Self::All => true,
            Self::Git => entry.source == "git",
            Self::Codex => entry.source == "codex",
            Self::Manual => entry.source == "manual",
            Self::Excluded => !entry.included,
        }
    }
}
#[derive(Debug, Deserialize, Clone, Default)]
pub struct State {
    pub time: String,
    pub repos: usize,
    pub sessions: usize,
    pub changed: usize,
    #[serde(default)]
    pub warnings: Vec<String>,
    pub storage: String,
}

#[derive(Debug, Deserialize, Clone, Default)]
pub struct Evidence {
    pub repo: String,
    #[serde(default)]
    pub r#ref: String,
    #[serde(default)]
    pub lines: Vec<String>,
    #[serde(default)]
    pub merge: bool,
}
#[derive(Debug, Deserialize, Clone)]
pub struct Entry {
    pub id: i64,
    pub day: Day,
    pub source: String,
    pub project: String,
    pub subject: String,
    pub original: String,
    pub at: String,
    pub included: bool,
    pub evidence: Evidence,
    #[serde(default)]
    pub summary: String,
    #[serde(default)]
    pub mirror: i64,
}
impl Entry {
    pub fn source_name(&self) -> &'static str {
        match self.source.as_str() {
            "git" => "Git",
            "codex" => "Codex",
            _ => "手工补记",
        }
    }
    pub fn text(&self) -> &str {
        if !self.summary.is_empty() {
            &self.summary
        } else {
            &self.subject
        }
    }
}
#[derive(Debug, Deserialize, Clone)]
pub struct Daily {
    pub edited: String,
    pub draft: String,
    pub version: String,
    pub stale: bool,
}
impl Daily {
    pub fn text(&self) -> &str {
        if !self.edited.is_empty() && !self.stale {
            &self.edited
        } else {
            &self.draft
        }
    }
}
#[derive(Debug, Deserialize, Clone)]
pub struct Report {
    pub kind: String,
    pub start: Day,
    pub end: Day,
    pub title: String,
    pub body: String,
    pub count: usize,
    pub dates: usize,
    pub projects: usize,
    pub missing: Vec<Day>,
    pub stale: Vec<Day>,
    pub review: Vec<Day>,
}
#[derive(Debug, Deserialize, Clone)]
pub struct Workspace {
    pub report: Report,
    pub state: State,
    pub calendar: BTreeMap<Day, usize>,
    pub day: Option<Daily>,
    #[serde(default)]
    pub items: Vec<Entry>,
}
#[derive(Debug, Deserialize, Clone)]
pub struct Archive {
    pub id: i64,
    pub kind: String,
    pub start: Day,
    pub end: Day,
    pub created: String,
    #[serde(rename = "versionCount")]
    pub versions: usize,
}
#[derive(Debug, Deserialize, Clone, Default)]
pub struct ArchivePage {
    pub rows: Vec<Archive>,
    pub total: usize,
}
#[derive(Debug, Deserialize, Clone)]
pub struct Version {
    pub id: i64,
    pub created: String,
}
#[derive(Debug, Deserialize, Clone)]
pub struct ArchiveBody {
    pub id: i64,
    pub kind: String,
    pub start: Day,
    pub end: Day,
    pub body: String,
    pub versions: Vec<Version>,
}
#[derive(Debug, Deserialize, Clone, Serialize, PartialEq)]
pub struct Config {
    pub roots: Vec<String>,
    pub extra_emails: Vec<String>,
    pub from: String,
    pub minutes: u32,
    pub projects: BTreeMap<String, String>,
    pub report_length: String,
    pub appearance: String,
    pub disable_git: bool,
    pub disable_codex: bool,
    #[serde(default)]
    pub preferred_path: String,
}
#[derive(Clone, Debug)]
pub struct ReportDraft {
    pub kind: String,
    pub start: Day,
    pub original: String,
    pub archived: bool,
}
#[derive(Clone, Debug)]
pub enum Mode {
    Browse,
    Write(ReportDraft),
    Brief(Day, Daily),
    Entry(Option<Box<Entry>>),
    Search,
    Audit,
}
impl Mode {
    pub fn editing(&self) -> bool {
        matches!(self, Self::Write(_) | Self::Entry(_) | Self::Brief(..))
    }
}
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn calendar_handles_month_ends_and_year_rollover() {
        let dec = Day::from_ymd_opt(2026, 12, 28).unwrap();
        assert_eq!(week_day(dec), "一");
        assert_eq!(
            period(dec, shift_day(dec, 6)),
            "2026年12月28日  –  2027年1月3日"
        );
        assert_eq!(
            shift_month(Day::from_ymd_opt(2024, 1, 31).unwrap(), 1).day(),
            29
        );
    }
}
