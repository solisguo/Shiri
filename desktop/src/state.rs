use crate::{
    model::*,
    platform,
    service::{self, Request},
};
use chrono::Datelike;
use gpui_kit::{
    component::{
        Theme, ThemeMode,
        input::{InputState, TextareaState},
    },
    prelude::*,
    *,
};
use serde::de::DeserializeOwned;
use serde_json::{Value, json};
use std::{collections::BTreeMap, time::Duration};

pub struct Fields {
    pub project: Entity<InputState>,
    pub date: Entity<InputState>,
    pub notes: Entity<TextareaState>,
    pub query: Entity<InputState>,
    pub emails: Entity<InputState>,
    pub from: Entity<InputState>,
    pub interval: Entity<InputState>,
    pub aliases: Entity<TextareaState>,
    pub included: bool,
}
impl Fields {
    fn new(w: &mut Window, c: &mut Context<Desk>) -> Self {
        fn text(w: &mut Window, c: &mut Context<Desk>, hint: &str) -> Entity<InputState> {
            c.new(|c| InputState::new(w, c).placeholder(hint.to_owned()))
        }
        Self {
            project: text(w, c, "填写项目名称"),
            date: text(w, c, "YYYY-MM-DD"),
            notes: c.new(|c| {
                TextareaState::new(w, c)
                    .rows(8)
                    .placeholder("写下具体工作、结果和待跟进的问题")
            }),
            query: text(w, c, "搜索项目、工作内容或提交号"),
            emails: text(w, c, "用逗号分隔多个邮箱"),
            from: text(w, c, "YYYY-MM-DD"),
            interval: text(w, c, "15"),
            aliases: c.new(|c| {
                TextareaState::new(w, c)
                    .rows(5)
                    .placeholder("每行一项，例如  project = 项目名称")
            }),
            included: true,
        }
    }
    fn set_config(&self, cfg: &Config, w: &mut Window, c: &mut Context<Desk>) {
        self.emails.update(c, |input, c| {
            input.set_value(cfg.extra_emails.join(", "), w, c)
        });
        self.interval
            .update(c, |input, c| input.set_value(cfg.minutes.to_string(), w, c));
        self.from
            .update(c, |input, c| input.set_value(cfg.from.clone(), w, c));
        let text = cfg
            .projects
            .iter()
            .map(|(key, name)| format!("{key} = {name}"))
            .collect::<Vec<_>>()
            .join("\n");
        self.aliases
            .update(c, |input, c| input.set_value(text, w, c));
    }
    fn read_config(&self, base: &Config, c: &App) -> Result<Config, String> {
        let mut cfg = base.clone();
        cfg.extra_emails = self
            .emails
            .read(c)
            .value()
            .split([',', '，', ';', '；', ' '])
            .map(str::trim)
            .filter(|s| !s.is_empty())
            .map(str::to_owned)
            .collect();
        cfg.minutes = self
            .interval
            .read(c)
            .value()
            .trim()
            .parse()
            .map_err(|_| "同步间隔需填写 1 到 1440 的整数")?;
        cfg.from = self.from.read(c).value().trim().to_owned();
        cfg.projects.clear();
        for (i, line) in self.aliases.read(c).value().lines().enumerate() {
            if line.trim().is_empty() {
                continue;
            }
            let (key, val) = line
                .split_once('=')
                .ok_or_else(|| format!("项目别名第 {} 行缺少等号", i + 1))?;
            if cfg
                .projects
                .insert(key.trim().into(), val.trim().into())
                .is_some()
            {
                return Err(format!("项目目录重复，{}", key.trim()));
            }
        }
        Ok(cfg)
    }
}

pub struct Desk {
    pub page: Page,
    pub mode: Mode,
    pub date: Day,
    pub month: Day,
    pub kind: String,
    pub length: String,
    pub filter: Filter,
    pub data: Option<Workspace>,
    pub archive: ArchivePage,
    pub history_page: usize,
    pub selected: Option<i64>,
    pub past: Option<ArchiveBody>,
    pub config: Option<Config>,
    pub prefs: Option<Config>,
    pub fields: Fields,
    pub search: Vec<Entry>,
    pub search_page: usize,
    pub searched: bool,
    pub audit: BTreeMap<Day, Vec<Entry>>,
    pub notice: String,
    pub failure: String,
    pub loading: bool,
    pub saving: bool,
    pub syncing: bool,
    pub more: bool,
    pub focus: FocusHandle,
    pub scroll: ScrollHandle,
    pub dark: bool,
    seq: u64,
    message_id: u64,
}

fn decode<T: DeserializeOwned>(req: Request) -> Result<T, String> {
    serde_json::from_value(req.execute()?).map_err(|e| format!("无法解析本机数据，{e}"))
}

impl Desk {
    pub fn new(w: &mut Window, c: &mut Context<Self>) -> Self {
        let focus = c.focus_handle();
        focus.focus(w, c);
        let mut view = Self {
            page: Page::Report,
            mode: Mode::Browse,
            date: today(),
            month: today().with_day(1).unwrap(),
            kind: "week".into(),
            length: "standard".into(),
            filter: Filter::All,
            data: None,
            archive: ArchivePage::default(),
            history_page: 1,
            selected: None,
            past: None,
            config: None,
            prefs: None,
            fields: Fields::new(w, c),
            search: vec![],
            search_page: 1,
            searched: false,
            audit: BTreeMap::new(),
            notice: String::new(),
            failure: String::new(),
            loading: false,
            saving: false,
            syncing: false,
            more: false,
            focus,
            scroll: ScrollHandle::new(),
            dark: false,
            seq: 0,
            message_id: 0,
        };
        c.subscribe_in(
            &view.fields.query,
            w,
            |s, _, event: &gpui_kit::component::input::InputEvent, w, c| {
                if matches!(
                    event,
                    gpui_kit::component::input::InputEvent::PressEnter { .. }
                ) && matches!(s.mode, Mode::Search)
                {
                    s.event(Event::Find(1), w, c);
                }
            },
        )
        .detach();
        let weak = c.weak_entity();
        w.observe_window_appearance(move |w, c| {
            let _ = weak.update(c, |s, c| {
                if let Some(cfg) = &s.config {
                    let appearance = cfg.appearance.clone();
                    s.apply_appearance(&appearance, w, c);
                }
            });
        })
        .detach();
        view.start(w, c);
        c.spawn_in(w, async move |this, c| {
            loop {
                c.background_executor().timer(Duration::from_secs(60)).await;
                let check = this.read_with(c, |s, _| {
                    !s.loading
                        && !s.saving
                        && !s.syncing
                        && matches!(s.mode, Mode::Browse)
                        && s.page != Page::Settings
                });
                match check {
                    Ok(false) => continue,
                    Err(_) => break,
                    Ok(true) => {}
                }
                let response = c
                    .background_spawn(async { decode::<State>(Request::get("status", &[])) })
                    .await;
                let _ = this.update_in(c, |s, w, c| {
                    if s.loading
                        || s.saving
                        || s.syncing
                        || !matches!(s.mode, Mode::Browse)
                        || s.page == Page::Settings
                    {
                        return;
                    }
                    if let Ok(status) = response
                        && s.data.as_ref().is_some_and(|d| d.state.time != status.time)
                    {
                        if s.page == Page::Archive {
                            if let Some(data) = s.data.as_mut() {
                                data.state = status;
                            }
                        } else {
                            s.refresh(w, c)
                        }
                    }
                });
            }
        })
        .detach();
        view
    }

    // Each read owns a sequence number. Older replies are discarded when navigation wins a race.
    fn run<T: Send + 'static>(
        &mut self,
        op: impl FnOnce() -> Result<T, String> + Send + 'static,
        done: impl FnOnce(&mut Self, T, &mut Window, &mut Context<Self>) + 'static,
        w: &mut Window,
        c: &mut Context<Self>,
    ) {
        self.seq += 1;
        let id = self.seq;
        self.loading = true;
        self.failure.clear();
        c.notify();
        c.spawn_in(w, async move |this, c| {
            let response = c.background_spawn(async move { op() }).await;
            let _ = this.update_in(c, |s, w, c| {
                if id != s.seq {
                    return;
                }
                s.loading = false;
                s.saving = false;
                s.syncing = false;
                match response {
                    Ok(value) => done(s, value, w, c),
                    Err(err) => s.failure = err,
                }
                c.notify();
            });
        })
        .detach();
    }

    fn start(&mut self, w: &mut Window, c: &mut Context<Self>) {
        self.run(
            || {
                platform::start_service()?;
                decode::<Config>(Request::get("settings", &[]))
            },
            |s, cfg, w, c| {
                s.apply_config(cfg, w, c);
                s.refresh(w, c);
            },
            w,
            c,
        );
    }

    fn apply_config(&mut self, cfg: Config, w: &mut Window, c: &mut Context<Self>) {
        self.fields.set_config(&cfg, w, c);
        self.length = cfg.report_length.clone();
        self.apply_appearance(&cfg.appearance, w, c);
        self.prefs = Some(cfg.clone());
        self.config = Some(cfg);
    }

    fn apply_appearance(&mut self, appearance: &str, w: &mut Window, c: &mut Context<Self>) {
        self.dark = appearance == "dark"
            || appearance == "system"
                && matches!(
                    w.appearance(),
                    WindowAppearance::Dark | WindowAppearance::VibrantDark
                );
        Theme::change(
            if self.dark {
                ThemeMode::Dark
            } else {
                ThemeMode::Light
            },
            Some(w),
            c,
        );
        c.notify();
    }

    fn params(&self, op: &str) -> Request {
        let (kind, len) = if self.page == Page::Report {
            (self.kind.as_str(), self.length.as_str())
        } else {
            ("week", "standard")
        };
        Request::get(
            op,
            &[
                ("date", &self.date.to_string()),
                ("kind", kind),
                ("length", len),
            ],
        )
    }

    pub fn refresh(&mut self, w: &mut Window, c: &mut Context<Self>) {
        self.more = false;
        if self.config.is_none() {
            self.start(w, c);
            return;
        }
        if self.page == Page::Archive {
            let page = self.history_page.to_string();
            self.run(
                move || decode::<ArchivePage>(Request::get("history", &[("page", &page)])),
                |s, data, w, c| {
                    let selected = data
                        .rows
                        .iter()
                        .find(|row| Some(row.id) == s.selected)
                        .or_else(|| data.rows.first())
                        .map(|x| x.id);
                    s.archive = data;
                    if let Some(id) = selected {
                        s.show_archive(id, true, w, c)
                    } else {
                        s.past = None;
                        s.selected = None
                    }
                },
                w,
                c,
            );
        } else {
            let req = self.params("data");
            self.run(
                move || decode::<Workspace>(req),
                |s, data, _, _| s.data = Some(data),
                w,
                c,
            );
        }
    }

    pub fn show_archive(&mut self, id: i64, select: bool, w: &mut Window, c: &mut Context<Self>) {
        if select {
            self.selected = Some(id);
        }
        self.top();
        self.run(
            move || decode::<ArchiveBody>(Request::get("history", &[("id", &id.to_string())])),
            |s, d, _, _| {
                s.past = Some(d);
            },
            w,
            c,
        );
    }

    fn top(&mut self) {
        self.scroll.set_offset(point(px(0.), px(0.)));
        self.more = false;
    }

    pub fn navigate(&mut self, page: Page, day: Day, w: &mut Window, c: &mut Context<Self>) {
        self.date = day.min(today());
        self.month = self.date.with_day(1).unwrap();
        self.mode = Mode::Browse;
        self.page = page;
        self.top();
        self.filter = Filter::All;
        self.focus.focus(w, c);
        if page == Page::Settings
            && let Some(cfg) = self.config.clone()
        {
            self.prefs = Some(cfg.clone());
            self.fields.set_config(&cfg, w, c);
        }
        self.refresh(w, c);
    }

    pub fn sync(&mut self, w: &mut Window, c: &mut Context<Self>) {
        if self.syncing || self.saving || self.loading {
            return;
        }
        self.syncing = true;
        self.run(
            || decode::<State>(Request::post("sync", json!({}))),
            |s, status, w, c| {
                s.toast(format!("同步完成，{} 条变更", status.changed), c);
                if let Some(data) = s.data.as_mut() {
                    data.state = status;
                }
                s.refresh(w, c);
            },
            w,
            c,
        );
    }

    pub fn toast(&mut self, message: impl Into<String>, c: &mut Context<Self>) {
        self.message_id += 1;
        let id = self.message_id;
        self.notice = message.into();
        c.notify();
        c.spawn(async move |this, c| {
            c.background_executor()
                .timer(Duration::from_millis(3300))
                .await;
            let _ = this.update(c, |s, c| {
                if s.message_id == id {
                    s.notice.clear();
                    c.notify()
                }
            });
        })
        .detach();
    }

    pub fn copy(&mut self, raw: bool, c: &mut Context<Self>) {
        let text = self.visible_body(c);
        if text.trim().is_empty() {
            return;
        }
        let text = if raw {
            text
        } else {
            service::plain_text(&text)
        };
        c.write_to_clipboard(ClipboardItem::new_string(text));
        self.toast("已复制到剪贴板", c);
    }
    pub fn visible_body(&self, c: &App) -> String {
        if matches!(self.mode, Mode::Write(_) | Mode::Brief(..)) {
            return self.fields.notes.read(c).value().into();
        }
        match self.page {
            Page::Archive => self.past.as_ref().map(|d| d.body.clone()),
            Page::Records => self
                .data
                .as_ref()
                .and_then(|d| d.day.as_ref())
                .map(|d| d.text().into()),
            _ => self.data.as_ref().map(|d| d.report.body.clone()),
        }
        .unwrap_or_default()
    }
    pub fn prompt(&mut self, c: &mut Context<Self>) {
        if let Some(d) = &self.data {
            let r = &d.report;
            let cmd = Request::post("prompt", json!({"kind":r.kind,"start":r.start,"end":r.end}));
            if let Ok(Value::String(text)) = cmd.execute() {
                c.write_to_clipboard(ClipboardItem::new_string(text));
                self.toast("已复制汇报指令", c);
            }
        }
    }

    pub fn export(&mut self, material: bool, w: &mut Window, c: &mut Context<Self>) {
        let context = if self.page == Page::Archive {
            self.past.as_ref().map(|a| (a.start, a.kind.clone()))
        } else {
            self.data
                .as_ref()
                .map(|d| (d.report.start, d.report.kind.clone()))
        };
        let Some((day, kind)) = context else { return };
        let filename = format!(
            "shiri-{kind}-{day}.{}",
            if material { "json" } else { "md" }
        );
        let dialog = c.prompt_for_new_path(&platform::home(), Some(&filename));
        let text = self.visible_body(c);
        let req = self.params("material");
        c.spawn_in(w, async move |this, c| {
            let Ok(Ok(Some(path))) = dialog.await else {
                return;
            };
            let result = c
                .background_spawn(async move {
                    let output = if material {
                        serde_json::to_vec_pretty(&req.execute()?).map_err(|e| e.to_string())?
                    } else {
                        text.into_bytes()
                    };
                    std::fs::write(&path, output).map_err(|e| e.to_string())
                })
                .await;
            let _ = this.update_in(c, |s, _, c| {
                match result {
                    Ok(()) => s.toast("已导出", c),
                    Err(e) => s.failure = e,
                }
                c.notify();
            });
        })
        .detach();
    }
}

#[derive(Clone, Debug)]
pub enum Event {
    Go(Page),
    Day(Day),
    MoveMonth(i32),
    Move(i32),
    Now,
    Refresh,
    Sync,
    More,
    Export(bool),
    Copy(bool),
    Prompt,
    Kind(&'static str),
    Length(&'static str),
    Filter(Filter),
    EditReport,
    Entry(Option<i64>),
    Brief(Day),
    Save,
    Cancel,
    Close,
    Refill,
    Clear,
    Include,
    Search,
    Find(usize),
    Audit,
    Select(i64),
    Version(i64),
    ArchivePage(usize),
    AddRoot,
    RemoveRoot(usize),
    ToggleGit,
    ToggleCodex,
    SetDefault(&'static str),
    Theme(&'static str),
    ShowFolder,
    Backup,
    DismissError,
}

impl Desk {
    pub fn unsaved(&self, c: &App) -> bool {
        let notes = self.fields.notes.read(c).value();
        match &self.mode {
            Mode::Write(d) => notes.as_ref() != d.original,
            Mode::Brief(_, d) => {
                notes.as_ref()
                    != if d.edited.is_empty() {
                        &d.draft
                    } else {
                        &d.edited
                    }
            }
            Mode::Entry(it) => {
                let (project, subject, include, date) = it
                    .as_ref()
                    .map(|e| (e.project.as_str(), e.subject.as_str(), e.included, e.day))
                    .unwrap_or(("", "", true, self.date));
                notes.as_ref() != subject
                    || self.fields.project.read(c).value().as_ref() != project
                    || self.fields.included != include
                    || self.fields.date.read(c).value().as_ref() != date.to_string()
            }
            Mode::Browse if self.page == Page::Settings => match (&self.config, &self.prefs) {
                (Some(a), Some(b)) => self.fields.read_config(b, c).as_ref() != Ok(a),
                _ => false,
            },
            _ => false,
        }
    }
    pub fn event(&mut self, action: Event, w: &mut Window, c: &mut Context<Self>) {
        if self.saving || (self.syncing && !matches!(action, Event::Close)) {
            return;
        }
        if matches!(action, Event::Clear) {
            let answer = w.prompt(
                PromptLevel::Warning,
                "清除这一天的人工校订？",
                Some("之后会采用自动小结，已经保存的报告不受影响。"),
                &["保留校订", "恢复自动整理"],
                c,
            );
            c.spawn_in(w, async move |this, c| {
                if answer.await == Ok(1) {
                    let _ = this.update_in(c, |s, w, c| s.apply(Event::Clear, w, c));
                }
            })
            .detach();
            return;
        }
        if matches!(
            action,
            Event::Cancel
                | Event::Go(_)
                | Event::Entry(_)
                | Event::Day(_)
                | Event::Now
                | Event::Close
                | Event::Refill
                | Event::Search
                | Event::Move(_)
        ) && self.unsaved(c)
        {
            let answer = w.prompt(
                PromptLevel::Warning,
                "放弃未保存的更改？",
                Some("当前内容还没有保存。"),
                &["继续编辑", "放弃更改"],
                c,
            );
            c.spawn_in(w, async move |this, c| {
                if answer.await == Ok(1) {
                    let _ = this.update_in(c, |s, w, c| s.apply(action, w, c));
                }
            })
            .detach();
            return;
        }
        self.apply(action, w, c);
    }

    fn apply(&mut self, action: Event, w: &mut Window, c: &mut Context<Self>) {
        if !matches!(action, Event::More) {
            self.more = false;
        }
        self.failure.clear();
        match action {
            Event::Close => w.remove_window(),
            Event::DismissError => {}
            Event::Go(page) => self.navigate(page, self.date, w, c),
            Event::Day(day) => self.navigate(Page::Records, day, w, c),
            Event::MoveMonth(n) => self.month = shift_month(self.month, n),
            Event::Move(n) => {
                let next = if self.page == Page::Records {
                    shift_day(self.date, n)
                } else {
                    match self.kind.as_str() {
                        "month" => shift_month(self.date, n),
                        "quarter" => shift_month(self.date, 3 * n),
                        "year" => shift_month(self.date, 12 * n),
                        _ => shift_day(self.date, n * 7),
                    }
                };
                self.navigate(self.page, next, w, c)
            }
            Event::Now => self.navigate(self.page, today(), w, c),
            Event::Refresh => self.refresh(w, c),
            Event::Sync => self.sync(w, c),
            Event::Kind(key) => {
                self.kind = key.into();
                self.navigate(Page::Report, self.date, w, c);
            }
            Event::Length(key) => {
                self.length = key.into();
                self.refresh(w, c);
            }
            Event::Filter(f) => {
                self.filter = f;
                self.top();
            }
            Event::More => self.more = !self.more,
            Event::Copy(raw) => self.copy(raw, c),
            Event::Export(material) => self.export(material, w, c),
            Event::Prompt => self.prompt(c),
            Event::ArchivePage(p) => {
                self.history_page = p;
                self.selected = None;
                self.refresh(w, c);
            }
            Event::Select(id) => self.show_archive(id, true, w, c),
            Event::Version(id) => self.show_archive(id, false, w, c),
            Event::EditReport => {
                let Some(draft) = self.make_draft() else {
                    return;
                };
                self.fields.notes.update(c, |field, c| {
                    field.set_value(draft.original.clone(), w, c);
                    field.focus(w, c);
                });
                self.mode = Mode::Write(draft);
                self.top();
            }
            Event::Entry(id) => {
                let item = id.and_then(|id| {
                    self.data
                        .as_ref()?
                        .items
                        .iter()
                        .find(|x| x.id == id)
                        .cloned()
                });
                if id.is_some() && item.is_none() {
                    return;
                }
                self.fields.included = item.as_ref().is_none_or(|e| e.included);
                self.fields
                    .date
                    .update(c, |field, c| field.set_value(self.date.to_string(), w, c));
                self.fields.project.update(c, |field, c| {
                    field.set_value(
                        item.as_ref().map(|e| e.project.clone()).unwrap_or_default(),
                        w,
                        c,
                    );
                    if item.is_none() {
                        field.focus(w, c);
                    }
                });
                self.fields.notes.update(c, |field, c| {
                    field.set_value(
                        item.as_ref().map(|e| e.subject.clone()).unwrap_or_default(),
                        w,
                        c,
                    );
                    if item.is_some() {
                        field.focus(w, c);
                    }
                });
                self.mode = Mode::Entry(item.map(Box::new));
                self.top();
            }
            Event::Brief(day) => {
                if self.page == Page::Records
                    && day == self.date
                    && let Some(daily) = self.data.as_ref().and_then(|d| d.day.clone())
                {
                    self.open_brief(day, daily, w, c);
                } else {
                    let req = Request::get(
                        "data",
                        &[
                            ("date", &day.to_string()),
                            ("kind", "week"),
                            ("length", "standard"),
                        ],
                    );
                    self.run(
                        move || decode::<Workspace>(req),
                        move |s, data, w, c| {
                            if let Some(daily) = data.day
                                && !daily.version.is_empty()
                            {
                                s.open_brief(day, daily, w, c)
                            } else {
                                s.failure = "当天已无纳入记录，请重新核对。".into();
                            }
                        },
                        w,
                        c,
                    );
                }
            }
            Event::Refill => {
                if let Mode::Brief(_, daily) = &self.mode {
                    self.fields
                        .notes
                        .update(c, |field, c| field.set_value(daily.draft.clone(), w, c));
                }
            }
            Event::Include => self.fields.included = !self.fields.included,
            Event::Clear => self.save(true, w, c),
            Event::Save => self.save(false, w, c),
            Event::Cancel => {
                self.seq += 1;
                self.loading = false;
                if self.page == Page::Settings
                    && let Some(cfg) = self.config.clone()
                {
                    self.prefs = Some(cfg.clone());
                    self.fields.set_config(&cfg, w, c);
                }
                self.mode = Mode::Browse;
                self.focus.focus(w, c);
                self.top();
            }
            Event::Search => {
                self.mode = Mode::Search;
                self.top();
                self.searched = false;
                self.search.clear();
                self.fields.query.update(c, |field, c| {
                    field.set_value("", w, c);
                    field.focus(w, c);
                });
            }
            Event::Find(page) => {
                let q = self.fields.query.read(c).value().trim().to_owned();
                if q.is_empty() {
                    self.search.clear();
                    self.searched = false;
                    return;
                }
                let req = Request::get("search", &[("q", &q), ("page", &page.to_string())]);
                self.run(
                    move || decode::<Vec<Entry>>(req),
                    move |s, items, _, _| {
                        s.top();
                        s.search = items;
                        s.search_page = page;
                        s.searched = true;
                    },
                    w,
                    c,
                );
            }
            Event::Audit => {
                let req = self.params("material");
                self.run(
                    move || {
                        #[derive(serde::Deserialize)]
                        struct Material {
                            items: Vec<Entry>,
                        }
                        decode::<Material>(req).map(|m| m.items)
                    },
                    |s, items, _, _| {
                        s.audit.clear();
                        for e in items {
                            s.audit.entry(e.day).or_default().push(e)
                        }
                        s.mode = Mode::Audit;
                        s.top();
                    },
                    w,
                    c,
                );
            }
            Event::AddRoot => {
                let dialog = c.prompt_for_paths(PathPromptOptions {
                    files: false,
                    directories: true,
                    multiple: true,
                    prompt: Some("选择项目目录".into()),
                });
                c.spawn_in(w, async move |this, c| {
                    if let Ok(Ok(Some(paths))) = dialog.await {
                        let _ = this.update_in(c, |s, _, c| {
                            if let Some(cfg) = &mut s.prefs {
                                for path in paths {
                                    let dir = path.to_string_lossy().into_owned();
                                    if !cfg.roots.contains(&dir) {
                                        cfg.roots.push(dir)
                                    }
                                }
                                c.notify();
                            }
                        });
                    }
                })
                .detach();
            }
            Event::RemoveRoot(i) => {
                if let Some(cfg) = &mut self.prefs
                    && i < cfg.roots.len()
                {
                    cfg.roots.remove(i);
                }
            }
            Event::ToggleGit => {
                if let Some(cfg) = &mut self.prefs {
                    cfg.disable_git = !cfg.disable_git
                }
            }
            Event::ToggleCodex => {
                if let Some(cfg) = &mut self.prefs {
                    cfg.disable_codex = !cfg.disable_codex
                }
            }
            Event::SetDefault(key) => {
                if let Some(cfg) = &mut self.prefs {
                    cfg.report_length = key.into()
                }
            }
            Event::Theme(key) => {
                if let Some(cfg) = &mut self.prefs {
                    cfg.appearance = key.into()
                }
            }
            Event::ShowFolder => c.open_with_system(&platform::data_path()),
            Event::Backup => {
                self.saving = true;
                self.run(
                    || Request::post("backup", json!({})).execute(),
                    |s, reply, _, c| {
                        if let Some(path) = reply["file"].as_str() {
                            s.toast(format!("已备份并校验  {path}"), c);
                        }
                    },
                    w,
                    c,
                );
            }
        }
        c.notify();
    }

    fn open_brief(&mut self, day: Day, daily: Daily, w: &mut Window, c: &mut Context<Self>) {
        let original = if daily.edited.is_empty() {
            daily.draft.clone()
        } else {
            daily.edited.clone()
        };
        self.fields.notes.update(c, |field, c| {
            field.set_value(original, w, c);
            field.focus(w, c);
        });
        self.mode = Mode::Brief(day, daily);
        self.top();
    }

    fn make_draft(&self) -> Option<ReportDraft> {
        if self.page == Page::Archive {
            self.past.as_ref().map(|r| ReportDraft {
                kind: r.kind.clone(),
                start: r.start,
                original: r.body.clone(),
                archived: true,
            })
        } else {
            self.data.as_ref().map(|d| ReportDraft {
                kind: d.report.kind.clone(),
                start: d.report.start,
                original: d.report.body.clone(),
                archived: false,
            })
        }
    }

    fn save(&mut self, clear: bool, w: &mut Window, c: &mut Context<Self>) {
        if self.saving || self.loading {
            return;
        }
        let text = self.fields.notes.read(c).value().trim().to_owned();
        let request = match &self.mode {
            Mode::Entry(item) => {
                let date = self.fields.date.read(c).value().trim().to_owned();
                let project = self.fields.project.read(c).value().trim().to_owned();
                if project.is_empty() || text.is_empty() {
                    self.failure = "请填写项目名称和工作内容。".into();
                    return;
                }
                Request::post(
                    "entry",
                    json!({"day":date,"id":item.as_ref().map_or(0,|e|e.id),
                    "project":project,"subject":text,"included":self.fields.included}),
                )
            }
            Mode::Brief(day, daily) => {
                if text.is_empty() && !clear {
                    self.failure = "请填写当日小结。".into();
                    return;
                }
                Request::post(
                    "brief",
                    json!({"day":day,"body":if clear{""}else{&text},"version":daily.version}),
                )
            }
            Mode::Browse if self.page == Page::Settings => {
                let Some(prefs) = &self.prefs else { return };
                match self.fields.read_config(prefs, c) {
                    Ok(cfg) => Request::post("settings", json!(cfg)),
                    Err(err) => {
                        self.failure = err;
                        return;
                    }
                }
            }
            Mode::Browse if self.page == Page::Report => {
                let Some(draft) = self.make_draft() else {
                    return;
                };
                Request::post(
                    "save",
                    json!({"kind":draft.kind,"day":draft.start,"body":draft.original}),
                )
            }
            Mode::Write(draft) => Request::post(
                "save",
                json!({"kind":draft.kind,"day":draft.start,"body":text}),
            ),
            _ => return,
        };
        let op = request.op.clone();
        self.saving = true;
        self.run(
            move || request.execute(),
            move |s, reply, w, c| {
                if op == "settings" {
                    match serde_json::from_value::<Config>(reply) {
                        Ok(cfg) => {
                            s.apply_config(cfg, w, c);
                            s.toast("设置已保存", c);
                            s.refresh(w, c)
                        }
                        Err(e) => s.failure = e.to_string(),
                    }
                    return;
                }
                if op == "save" {
                    if let Mode::Write(draft) = &s.mode
                        && !draft.archived
                        && let Some(data) = s.data.as_mut()
                    {
                        data.report.body = text.clone();
                    }
                    s.selected = reply["id"].as_i64();
                    s.toast(
                        if reply["created"] == true {
                            "已保存到报告存档"
                        } else {
                            "内容没有变化，已保留原存档"
                        },
                        c,
                    );
                } else {
                    s.toast("已保存", c)
                }
                s.mode = Mode::Browse;
                s.focus.focus(w, c);
                s.top();
                if op == "entry" {
                    let date = s
                        .fields
                        .date
                        .read(c)
                        .value()
                        .trim()
                        .parse::<Day>()
                        .unwrap_or(s.date);
                    s.navigate(Page::Records, date, w, c);
                } else if op != "save" || s.page == Page::Archive {
                    s.refresh(w, c)
                }
            },
            w,
            c,
        );
    }
}
