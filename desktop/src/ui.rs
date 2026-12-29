use crate::{
    model::*,
    state::{Desk, Event},
};
use chrono::Datelike;
use gpui_kit::{
    assets::IconName as Glyph,
    component::{
        Icon,
        input::{Input, Textarea},
        switch::Switch,
        tooltip::Tooltip,
    },
    prelude::*,
    *,
};

mod editors;
mod preferences;
mod reader;

#[derive(Clone, Copy)]
struct Ink {
    paper: Hsla,
    sidebar: Hsla,
    tint: Hsla,
    hover: Hsla,
    line: Hsla,
    text: Hsla,
    muted: Hsla,
    accent: Hsla,
    wash: Hsla,
    weak: Hsla,
    alert: Hsla,
    negative: Hsla,
}
impl Ink {
    fn new(dark: bool) -> Self {
        let colors = if dark {
            [
                0x1a1c1e, 0x212427, 0x25282a, 0x303538, 0x34393d, 0xf1f2ef, 0xadb5b5, 0x83cebc,
                0x253b37, 0x737c80, 0xf5b873, 0xff938b,
            ]
        } else {
            [
                0xffffff, 0xf6f7f5, 0xf7f8f6, 0xe9ede9, 0xe7eae6, 0x1f2523, 0x646e69, 0x176b5e,
                0xe5f2ed, 0xb7bfbb, 0x94530d, 0xaf302c,
            ]
        };
        let [
            paper,
            sidebar,
            tint,
            hover,
            line,
            text,
            muted,
            accent,
            wash,
            weak,
            alert,
            negative,
        ] = colors.map(|n| rgb(n).into());
        Self {
            paper,
            sidebar,
            tint,
            hover,
            line,
            text,
            muted,
            accent,
            wash,
            weak,
            alert,
            negative,
        }
    }
}
fn row() -> Div {
    div().flex().flex_row().items_center()
}
fn col() -> Div {
    div().flex().flex_col().min_w_0()
}
fn gap() -> Div {
    div().flex_1().min_w_0()
}
fn label(t: impl Into<SharedString>, size: f32, color: Hsla) -> Div {
    div()
        .text_size(px(size))
        .line_height(px((size * 1.52).round()))
        .text_color(color)
        .child(t.into())
}
fn icon(glyph: Glyph, n: f32) -> Icon {
    Icon::new(glyph).size(px(n))
}
fn line(p: Ink) -> Div {
    div().w_full().h(px(1.)).flex_shrink_0().bg(p.line)
}
fn semibold() -> FontWeight {
    FontWeight::SEMIBOLD
}

impl Desk {
    fn ink(&self) -> Ink {
        Ink::new(self.dark)
    }
    fn control(
        &self,
        event: Event,
        name: impl Into<SharedString>,
        c: &mut Context<Self>,
    ) -> Stateful<Div> {
        let title = name.into();
        let p = self.ink();
        let id: SharedString = format!("{event:?}-{title}").into();
        row()
            .id(id)
            .role(Role::Button)
            .aria_label(title)
            .tab_stop(true)
            .cursor_pointer()
            .rounded(px(8.))
            .text_color(p.muted)
            .text_size(px(14.))
            .line_height(px(20.))
            .flex_shrink_0()
            .gap(px(7.))
            .hover(move |e| e.bg(p.hover).text_color(p.text))
            .focus_visible(move |e| e.bg(p.wash).text_color(p.accent))
            .on_click(c.listener(move |s, _, w, c| s.event(event.clone(), w, c)))
    }
    fn btn(
        &self,
        event: Event,
        glyph: Glyph,
        name: &'static str,
        c: &mut Context<Self>,
    ) -> Stateful<Div> {
        self.control(event, name, c)
            .h(px(34.))
            .px(px(11.))
            .child(icon(glyph, 16.))
            .child(name)
    }
    fn primary(
        &self,
        event: Event,
        glyph: Glyph,
        name: &'static str,
        c: &mut Context<Self>,
    ) -> Stateful<Div> {
        let p = self.ink();
        self.btn(event, glyph, name, c)
            .bg(p.text)
            .text_color(p.paper)
            .px(px(14.))
            .font_weight(FontWeight::MEDIUM)
    }
    fn tool(
        &self,
        event: Event,
        glyph: Glyph,
        name: &'static str,
        c: &mut Context<Self>,
    ) -> Stateful<Div> {
        self.control(event, name, c)
            .size(px(32.))
            .justify_center()
            .child(icon(glyph, 16.))
            .tooltip(move |w, c| Tooltip::new(name).build(w, c))
    }
    fn segment(
        &self,
        event: Event,
        name: &'static str,
        selected: bool,
        c: &mut Context<Self>,
    ) -> Stateful<Div> {
        let p = self.ink();
        self.control(event, name, c)
            .h(px(30.))
            .px(px(11.))
            .justify_center()
            .when(selected, |e| {
                e.bg(p.hover)
                    .text_color(p.text)
                    .font_weight(FontWeight::MEDIUM)
            })
            .child(name)
    }
    fn nav(
        &self,
        page: Page,
        glyph: Glyph,
        name: &'static str,
        c: &mut Context<Self>,
    ) -> Stateful<Div> {
        let p = self.ink();
        self.control(Event::Go(page), name, c)
            .w_full()
            .h(px(38.))
            .px(px(14.))
            .gap(px(12.))
            .when(page == self.page, |e| {
                e.bg(p.hover)
                    .text_color(p.text)
                    .font_weight(FontWeight::SEMIBOLD)
            })
            .child(icon(glyph, 17.))
            .child(name)
    }
    fn calendar(&self, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let month = self.month;
        let start = shift_day(month, -(month.weekday().num_days_from_monday() as i32));
        let current = today();
        let header = row()
            .justify_between()
            .child(
                label(
                    format!("{}年{}月", month.year(), month.month()),
                    14.,
                    p.text,
                )
                .font_weight(semibold()),
            )
            .child(
                row()
                    .child(
                        self.tool(Event::MoveMonth(-1), Glyph::ChevronLeft, "上个月", c)
                            .size(px(25.)),
                    )
                    .when(
                        month.month() != current.month() || month.year() != current.year(),
                        |e| {
                            e.child(
                                self.tool(Event::MoveMonth(1), Glyph::ChevronRight, "下个月", c)
                                    .size(px(25.)),
                            )
                        },
                    ),
            );
        let mut calendar = col().gap(px(5.)).child(header).child(
            row()
                .mt(px(5.))
                .justify_between()
                .children(WEEKDAYS.map(|day| label(day, 12., p.muted).w(px(25.)).text_center())),
        );
        for week in 0..6 {
            let mut dates = row().justify_between();
            for i in 0..7 {
                let d = shift_day(start, week * 7 + i);
                let in_month = d.month() == month.month();
                let count = self
                    .data
                    .as_ref()
                    .and_then(|s| s.calendar.get(&d))
                    .copied()
                    .unwrap_or_default();
                let active = d == self.date && in_month;
                let tint = if d > current || !in_month {
                    p.weak
                } else if d == current {
                    p.accent
                } else {
                    p.text
                };
                let inside = col()
                    .items_center()
                    .justify_center()
                    .size(px(25.))
                    .rounded(px(8.))
                    .when(active, |v| v.bg(p.accent))
                    .when(!active && d == current, |v| v.bg(p.wash))
                    .child(label(
                        d.day().to_string(),
                        13.,
                        if active { p.paper } else { tint },
                    ))
                    .when(!active && count > 0 && in_month, |v| {
                        v.child(
                            div()
                                .absolute()
                                .bottom(px(0.))
                                .size(px(3.))
                                .rounded_full()
                                .bg(p.accent),
                        )
                    });
                dates = if d <= current && in_month {
                    let hint = format!("{}  ·  {count} 条记录", display_date(d));
                    dates.child(
                        self.control(Event::Day(d), hint.clone(), c)
                            .size(px(25.))
                            .child(inside)
                            .tooltip(move |w, c| Tooltip::new(hint.clone()).build(w, c)),
                    )
                } else {
                    dates.child(inside)
                };
            }
            calendar = calendar.child(dates);
            if shift_day(start, (week + 1) * 7).month() != month.month() {
                break;
            }
        }
        calendar
    }
    fn sidebar(&self, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let s = self.data.as_ref().map(|d| &d.state);
        let sync = if self.syncing {
            "正在同步…".into()
        } else if let Some(st) = s {
            if st.time.starts_with("0001") {
                "尚未同步".into()
            } else if st.warnings.is_empty() {
                format!("{} 已同步", clock(&st.time))
            } else {
                format!("{} 条同步提醒", st.warnings.len())
            }
        } else {
            "本机数据".into()
        };
        col()
            .w(px(236.))
            .flex_shrink_0()
            .h_full()
            .bg(p.sidebar)
            .border_r_1()
            .border_color(p.line)
            .px(px(14.))
            .pb(px(15.))
            .pt(px(if cfg!(target_os = "macos") { 52. } else { 22. }))
            .child(
                row()
                    .px(px(12.))
                    .gap(px(9.))
                    .mb(px(24.))
                    .child(div().text_color(p.accent).child(icon(Glyph::Sunrise, 25.)))
                    .child(
                        label("Shiri", 23., p.text)
                            .font_weight(semibold())
                            .font_family("Instrument Sans"),
                    ),
            )
            .child(
                col()
                    .gap(px(4.))
                    .child(self.nav(Page::Report, Glyph::FileText, "工作报告", c))
                    .child(self.nav(Page::Records, Glyph::CalendarDays, "工作记录", c))
                    .child(self.nav(Page::Archive, Glyph::Archive, "报告存档", c)),
            )
            .child(div().px(px(10.)).my(px(22.)).child(line(p)))
            .child(div().px(px(9.)).child(self.calendar(c)))
            .child(gap())
            .child(self.nav(Page::Settings, Glyph::Settings, "设置", c))
            .child(
                row()
                    .pl(px(14.))
                    .pr(px(3.))
                    .mt(px(10.))
                    .gap(px(8.))
                    .child(div().size(px(6.)).rounded_full().bg(
                        if s.is_some_and(|d| !d.warnings.is_empty()) {
                            p.alert
                        } else {
                            p.accent
                        },
                    ))
                    .child(label(sync, 12., p.muted))
                    .child(gap())
                    .child(self.tool(Event::Sync, Glyph::RefreshCw, "立即同步", c)),
            )
    }
}

impl Render for Desk {
    fn render(&mut self, w: &mut Window, c: &mut Context<Self>) -> impl IntoElement {
        let p = self.ink();
        let mut canvas = col()
            .flex_1()
            .h_full()
            .bg(p.paper)
            .px(px(if w.viewport_size().width < px(1025.) {
                26.
            } else {
                42.
            }))
            .pt(px(if cfg!(target_os = "macos") { 42. } else { 30. }))
            .pb(px(17.));
        if !self.failure.is_empty() {
            canvas = canvas.child(
                row()
                    .mb(px(16.))
                    .gap(px(9.))
                    .text_color(p.negative)
                    .child(icon(Glyph::CircleAlert, 16.))
                    .child(label(self.failure.clone(), 14., p.negative).flex_1())
                    .when(!self.mode.editing(), |r| {
                        r.child(self.btn(Event::Refresh, Glyph::RefreshCw, "重试", c))
                    })
                    .child(self.tool(Event::DismissError, Glyph::X, "关闭提示", c)),
            );
        }
        if self.loading && !self.saving {
            canvas = canvas.child(col().flex_1().justify_center().items_center().child(label(
                if self.syncing {
                    "正在同步本机记录…"
                } else {
                    "正在读取…"
                },
                14.,
                p.muted,
            )));
        } else if let Some(d) = self.data.as_ref() {
            let view = match &self.mode {
                Mode::Browse => match self.page {
                    Page::Report => self.report(d, c),
                    Page::Records => self.records(d, c),
                    Page::Archive => self.archive_view(c),
                    Page::Settings => self
                        .prefs
                        .as_ref()
                        .map(|cfg| self.preferences(cfg, &d.state, c))
                        .unwrap_or_else(col),
                },
                Mode::Write(draft) => self.write(draft, c),
                Mode::Brief(day, daily) => self.brief(*day, daily, c),
                Mode::Entry(item) => self.entry_editor(item.as_deref(), c),
                Mode::Audit => self.audit_view(c),
                Mode::Search => self.search_view(c),
            };
            canvas = canvas.child(view);
        } else if !self.loading {
            canvas = canvas.child(row().gap(px(12.)).child(self.btn(
                Event::ShowFolder,
                Glyph::Folder,
                "打开数据目录",
                c,
            )));
        }
        row()
            .size_full()
            .bg(p.paper)
            .text_color(p.text)
            .font_family(if cfg!(target_os = "macos") {
                "PingFang SC"
            } else if cfg!(windows) {
                "Microsoft YaHei UI"
            } else {
                "sans-serif"
            })
            .text_size(px(14.))
            .line_height(px(22.))
            .track_focus(&self.focus)
            .on_action(c.listener(|s, _: &crate::Close, w, c| s.event(Event::Close, w, c)))
            .on_action(c.listener(|s, _: &crate::Save, w, c| s.event(Event::Save, w, c)))
            .on_action(c.listener(|s, _: &crate::OpenSettings, w, c| {
                s.event(Event::Go(Page::Settings), w, c)
            }))
            .on_action(
                c.listener(|s, _: &crate::ReportPage, w, c| s.event(Event::Go(Page::Report), w, c)),
            )
            .on_action(c.listener(|s, _: &crate::RecordsPage, w, c| {
                s.event(Event::Go(Page::Records), w, c)
            }))
            .on_action(c.listener(|s, _: &crate::ArchivePage, w, c| {
                s.event(Event::Go(Page::Archive), w, c)
            }))
            .on_action(c.listener(|s, _: &crate::Find, w, c| s.event(Event::Search, w, c)))
            .on_action(
                c.listener(|s, _: &crate::NewRecord, w, c| s.event(Event::Entry(None), w, c)),
            )
            .on_action(c.listener(|s, _: &crate::Sync, w, c| s.event(Event::Sync, w, c)))
            .child(self.sidebar(c))
            .child(canvas)
            .when(!self.notice.is_empty(), |v| {
                v.child(
                    div()
                        .absolute()
                        .bottom(px(62.))
                        .right(px(26.))
                        .rounded(px(10.))
                        .bg(p.text)
                        .text_color(p.paper)
                        .text_size(px(13.))
                        .px(px(15.))
                        .py(px(8.))
                        .child(self.notice.clone()),
                )
            })
    }
}
