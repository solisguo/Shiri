use super::*;

impl Desk {
    pub(super) fn period_header(&self, day: bool, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let current = self.data.as_ref().map(|d| &d.report);
        let title = if day {
            format!("{}  周{}", display_date(self.date), week_day(self.date))
        } else {
            current.map_or("工作报告".to_owned(), |r| r.title.clone())
        };
        let at_end = if day {
            self.date >= today()
        } else {
            current.is_some_and(|r| r.end >= today())
        };
        let right = row()
            .gap(px(6.))
            .when(day, |v| {
                v.child(self.btn(Event::Search, Glyph::Search, "搜索", c))
                    .child(self.primary(Event::Entry(None), Glyph::Plus, "补记", c))
            })
            .when(!day && current.is_some_and(|r| r.count > 0), |v| {
                v.child(self.btn(Event::EditReport, Glyph::SquarePen, "编辑", c))
                    .when(current.is_some_and(|r| !r.body.is_empty()), |v| {
                        v.child(self.btn(Event::Copy(false), Glyph::Copy, "复制", c))
                            .child(self.primary(Event::Save, Glyph::Archive, "存档", c))
                    })
                    .child(self.tool(Event::More, Glyph::Ellipsis, "导出和更多操作", c))
            });
        let bar = row()
            .gap(px(5.))
            .child(label(title, 25., p.text).font_weight(semibold()).mr(px(7.)))
            .child(
                self.tool(Event::Move(-1), Glyph::ChevronLeft, "上一期", c)
                    .size(px(27.)),
            )
            .when(!at_end, |v| {
                v.child(
                    self.tool(Event::Move(1), Glyph::ChevronRight, "下一期", c)
                        .size(px(27.)),
                )
            })
            .when(at_end, |v| {
                v.child(
                    row()
                        .size(px(27.))
                        .justify_center()
                        .text_color(p.weak)
                        .child(icon(Glyph::ChevronRight, 16.)),
                )
            })
            .when(!at_end, |v| {
                v.child(
                    self.control(Event::Now, if day { "今天" } else { "本期" }, c)
                        .px(px(9.))
                        .h(px(26.))
                        .text_size(px(13.))
                        .child(if day { "今天" } else { "本期" }),
                )
            })
            .child(gap())
            .child(right);
        let subtitle = if day {
            format!(
                "{}年  ·  {} 条记录已纳入报告",
                self.date.year(),
                self.data
                    .as_ref()
                    .and_then(|d| d.calendar.get(&self.date))
                    .copied()
                    .unwrap_or_default()
            )
        } else {
            current
                .map(|r| {
                    format!(
                        "{}     ·     {} 天   {} 个项目   {} 条记录",
                        period(r.start, r.end),
                        r.dates,
                        r.projects,
                        r.count
                    )
                })
                .unwrap_or_default()
        };
        col()
            .gap(px(6.))
            .child(bar)
            .child(label(subtitle, 13., p.muted))
    }

    pub(super) fn extras(&self, c: &mut Context<Self>) -> Div {
        row()
            .gap(px(6.))
            .justify_end()
            .py(px(7.))
            .px(px(6.))
            .rounded(px(10.))
            .bg(self.ink().tint)
            .child(self.btn(Event::Copy(true), Glyph::ClipboardCopy, "复制 Markdown", c))
            .child(self.btn(Event::Export(false), Glyph::FileDown, "导出报告", c))
            .child(self.btn(Event::Export(true), Glyph::FileOutput, "导出素材", c))
            .child(self.btn(Event::Prompt, Glyph::MessageSquareText, "复制润色指令", c))
    }

    pub(super) fn report(&self, data: &Workspace, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let r = &data.report;
        let kinds = row().gap(px(2.)).children(
            KINDS.map(|(id, name)| self.segment(Event::Kind(id), name, self.kind == id, c)),
        );
        let length = row().gap(px(2.)).children(
            LENGTHS.map(|(id, name)| self.segment(Event::Length(id), name, self.length == id, c)),
        );
        let mut view = col()
            .flex_1()
            .min_h_0()
            .child(self.period_header(false, c))
            .when(self.more, |v| v.child(self.extras(c).mt(px(12.))))
            .child(
                row()
                    .gap(px(7.))
                    .pt(px(22.))
                    .pb(px(15.))
                    .child(kinds)
                    .child(gap())
                    .when(self.kind == "week", |e| e.child(length))
                    .child(self.tool(Event::Refresh, Glyph::RefreshCw, "重新生成自动稿", c)),
            )
            .child(line(p));
        if r.count == 0 {
            return view.child(self.empty(c));
        }
        let mut sheet = col()
            .id("manuscript")
            .flex_1()
            .min_h_0()
            .overflow_y_scroll()
            .track_scroll(&self.scroll);
        if r.kind == "week" {
            for day in r.stale.iter().chain(&r.review) {
                let reason = if r.stale.contains(day) {
                    "记录有变化，暂用自动小结"
                } else {
                    "缺少可直接汇报的结果"
                };
                sheet = sheet.child(
                    row()
                        .gap(px(9.))
                        .mt(px(14.))
                        .text_color(p.alert)
                        .child(icon(Glyph::CircleAlert, 16.))
                        .child(label(
                            format!("{}的{reason}", display_date(*day)),
                            13.,
                            p.alert,
                        ))
                        .child(gap())
                        .child(self.btn(Event::Brief(*day), Glyph::Pencil, "复核", c)),
                );
            }
        }
        sheet = sheet.child(self.reader(&r.body, r.start, r.kind == "week", true, c));
        if !r.missing.is_empty() {
            let missing = r
                .missing
                .iter()
                .take(6)
                .map(|d| format!("{}/{}", d.month(), d.day()))
                .collect::<Vec<_>>()
                .join("、");
            let text = if r.missing.len() <= 6 {
                format!("暂无记录的工作日   {missing}")
            } else {
                format!("有 {} 个工作日暂无记录，未扣除节假日", r.missing.len())
            };
            sheet = sheet.child(label(text, 13., p.muted).py(px(16.)));
        }
        view = view.child(sheet).child(line(p));
        view.child(
            row()
                .pt(px(13.))
                .gap(px(12.))
                .child(label(
                    if r.end > today() {
                        format!("已整理至{}", display_date(today()))
                    } else {
                        "已整理整个周期".into()
                    },
                    13.,
                    p.muted,
                ))
                .child(label(
                    format!(
                        "{} 字",
                        r.body.chars().filter(|ch| !ch.is_whitespace()).count()
                    ),
                    13.,
                    p.muted,
                ))
                .child(gap())
                .child(self.btn(Event::Audit, Glyph::ListChecks, "核对明细", c))
                .child(self.btn(Event::Export(false), Glyph::ArrowDownToLine, "导出", c)),
        )
    }

    // A date in the manuscript is an entry point to that day's reusable summary.
    fn reader(
        &self,
        body: &str,
        start: Day,
        weekly: bool,
        live: bool,
        c: &mut Context<Self>,
    ) -> Div {
        let p = self.ink();
        let mut output = col().pb(px(9.));
        let mut blocks: Vec<(String, Vec<String>)> = Vec::new();
        for raw in body.lines() {
            let text = raw.trim();
            if text.is_empty() {
                continue;
            }
            if let Some(head) = text.strip_prefix("# ") {
                if !head.ends_with('）') || !head.contains(" 至 ") {
                    output = output.child(
                        label(head.to_owned(), 20., p.text)
                            .font_weight(semibold())
                            .pt(px(18.)),
                    )
                }
                continue;
            }
            if let Some(head) = text.strip_prefix("## ") {
                blocks.push((head.to_owned(), vec![]));
                continue;
            }
            if blocks.is_empty() {
                blocks.push((String::new(), vec![]))
            }
            if let Some((_, lines)) = blocks.last_mut() {
                lines.push(text.to_owned());
            }
        }
        for (i, (heading, lines)) in blocks.into_iter().enumerate() {
            let day = (0..7).map(|n| shift_day(start, n)).find(|day| {
                weekly && heading == format!("{}（周{}）", display_date(*day), week_day(*day))
            });
            let mut content = col().flex_1().gap(px(12.));
            if day.is_none() && !heading.is_empty() {
                content = content.child(label(heading, 17., p.text).font_weight(semibold()));
            }
            for line in lines {
                let parts = line
                    .split_once(". ")
                    .filter(|(n, _)| n.parse::<u32>().is_ok());
                let text = parts.map_or(line.as_str(), |(_, s)| s).to_owned();
                content = content.child(
                    div()
                        .flex()
                        .flex_row()
                        .items_start()
                        .gap(px(10.))
                        .when_some(parts, |e, (n, _)| {
                            e.child(
                                label(format!("{n}."), 14., p.muted)
                                    .font_family("Instrument Sans")
                                    .line_height(px(27.))
                                    .w(px(19.))
                                    .flex_shrink_0()
                                    .text_right(),
                            )
                        })
                        .child(
                            label(text, 15., p.text)
                                .line_height(px(27.))
                                .flex_1()
                                .min_w_0()
                                .whitespace_normal(),
                        ),
                );
            }
            let mut block = div()
                .flex()
                .flex_row()
                .items_start()
                .gap(px(18.))
                .py(px(24.))
                .when(i > 0, |v| v.border_t_1().border_color(p.line));
            if let Some(d) = day {
                let color = if d == today() { p.accent } else { p.text };
                let date = col()
                    .w(px(87.))
                    .flex_shrink_0()
                    .gap(px(5.))
                    .child(
                        row()
                            .gap(px(8.))
                            .items_baseline()
                            .child(
                                label(format!("{:02}", d.day()), 26., color)
                                    .font_family("Instrument Sans")
                                    .font_weight(FontWeight::MEDIUM)
                                    .line_height(px(29.)),
                            )
                            .child(label(format!("周{}", week_day(d)), 13., color)),
                    )
                    .child(label(format!("{}月", d.month()), 13., p.muted));
                block = if live {
                    block.child(
                        col().id(("report-day", i)).gap(px(7.)).child(date).child(
                            self.control(Event::Brief(d), "校订当日小结", c)
                                .h(px(25.))
                                .text_size(px(12.))
                                .gap(px(4.))
                                .text_color(p.muted)
                                .child(icon(Glyph::PenLine, 13.))
                                .child("校订"),
                        ),
                    )
                } else {
                    block.child(date)
                };
            }
            output = output.child(block.child(content));
        }
        output
    }

    pub(super) fn empty(&self, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let setup = self.config.as_ref().is_some_and(|cfg| cfg.roots.is_empty());
        col()
            .flex_1()
            .items_center()
            .justify_center()
            .gap(px(12.))
            .child(
                div()
                    .text_color(p.accent)
                    .child(icon(Glyph::NotebookPen, 32.)),
            )
            .child(
                label(
                    if setup {
                        "从第一条工作记录开始"
                    } else {
                        "这段时间还没有工作记录"
                    },
                    19.,
                    p.text,
                )
                .font_weight(semibold()),
            )
            .child(label(
                if setup {
                    "选择项目目录，自动整理 Git 提交和 Codex 会话。也可以手工记录。"
                } else {
                    "可以补记会议、沟通或还没有提交的工作。"
                },
                14.,
                p.muted,
            ))
            .child(
                row()
                    .gap(px(8.))
                    .pt(px(10.))
                    .when(setup, |v| {
                        v.child(self.primary(
                            Event::Go(Page::Settings),
                            Glyph::FolderPlus,
                            "设置采集目录",
                            c,
                        ))
                    })
                    .child(self.btn(Event::Entry(None), Glyph::Plus, "手工补记", c)),
            )
    }
}

impl Desk {
    pub(super) fn records(&self, d: &Workspace, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let items = d
            .items
            .iter()
            .rev()
            .filter(|e| self.filter.matches(e))
            .collect::<Vec<_>>();
        let mut list = col()
            .id("records")
            .flex_1()
            .min_h_0()
            .overflow_y_scroll()
            .track_scroll(&self.scroll)
            .pt(px(23.));
        if let Some(day) = &d.day
            && !day.version.is_empty()
        {
            let status = if day.stale {
                "待复核"
            } else if day.edited.is_empty() {
                "自动整理"
            } else {
                "已校订"
            };
            list = list.child(
                col()
                    .bg(p.tint)
                    .rounded(px(16.))
                    .p(px(19.))
                    .gap(px(11.))
                    .child(
                        row()
                            .gap(px(12.))
                            .child(label("当日小结", 16., p.text).font_weight(semibold()))
                            .child(label(
                                status,
                                13.,
                                if day.stale { p.alert } else { p.muted },
                            ))
                            .child(gap())
                            .when(!day.text().is_empty(), |e| {
                                e.child(self.tool(Event::Copy(false), Glyph::Copy, "复制小结", c))
                            })
                            .child(self.btn(
                                Event::Brief(self.date),
                                Glyph::PenLine,
                                "编辑小结",
                                c,
                            )),
                    )
                    .when(day.stale, |e| {
                        e.child(label(
                            "记录已变化，复核前周报会采用最新自动小结。",
                            13.,
                            p.alert,
                        ))
                    })
                    .child(
                        label(
                            if day.text().is_empty() {
                                "缺少可直接汇报的结果，请补充小结。".to_owned()
                            } else {
                                day.text().to_owned()
                            },
                            15.,
                            p.text,
                        )
                        .line_height(px(27.))
                        .whitespace_normal(),
                    ),
            );
        }
        list = list.child(
            row()
                .gap(px(3.))
                .mt(px(20.))
                .mb(px(16.))
                .children(
                    [
                        (Filter::All, "全部"),
                        (Filter::Git, "Git"),
                        (Filter::Codex, "Codex"),
                        (Filter::Manual, "补记"),
                        (Filter::Excluded, "已排除"),
                    ]
                    .map(|(id, name)| self.segment(Event::Filter(id), name, self.filter == id, c)),
                )
                .child(gap())
                .child(self.btn(Event::Go(Page::Report), Glyph::FileText, "查看报告", c)),
        );
        if items.is_empty() {
            list = list.child(
                col()
                    .py(px(46.))
                    .items_center()
                    .gap(px(15.))
                    .child(label(
                        if d.items.is_empty() {
                            "当天还没有工作记录"
                        } else {
                            "没有匹配的记录"
                        },
                        15.,
                        p.muted,
                    ))
                    .when(d.items.is_empty(), |v| {
                        v.child(self.btn(Event::Entry(None), Glyph::Plus, "补记工作", c))
                    })
                    .when(!d.items.is_empty(), |v| {
                        v.child(self.btn(Event::Filter(Filter::All), Glyph::List, "查看全部", c))
                    }),
            );
        }
        for item in items {
            list = list.child(line(p)).child(self.entry_row(item, false, c));
        }
        col()
            .flex_1()
            .min_h_0()
            .child(self.period_header(true, c))
            .child(list)
    }

    pub(super) fn entry_row(&self, e: &Entry, jump: bool, c: &mut Context<Self>) -> Stateful<Div> {
        let p = self.ink();
        let time = if jump {
            e.day.to_string()
        } else {
            clock(&e.at).to_owned()
        };
        let action = if jump {
            Event::Day(e.day)
        } else {
            Event::Entry(Some(e.id))
        };
        let note = if !e.included {
            if e.mirror != 0 {
                "跨仓重复，已排除"
            } else if e.evidence.merge {
                "合并提交，已排除"
            } else {
                "已排除"
            }
        } else if !jump && e.subject != e.original {
            "已校订"
        } else {
            ""
        };
        self.control(action, e.project.clone(), c)
            .w_full()
            .items_start()
            .gap(px(14.))
            .py(px(17.))
            .px(px(10.))
            .child(
                label(time, 13., p.muted)
                    .w(px(if jump { 86. } else { 46. }))
                    .font_family("Instrument Sans")
                    .flex_shrink_0(),
            )
            .child(
                col()
                    .flex_1()
                    .gap(px(6.))
                    .child(
                        row()
                            .gap(px(9.))
                            .child(
                                label(e.project.clone(), 14., p.text)
                                    .font_weight(semibold())
                                    .min_w_0()
                                    .truncate(),
                            )
                            .when(!jump, |v| v.child(label(e.source_name(), 12., p.muted)))
                            .child(label(note, 12., p.muted)),
                    )
                    .child(
                        label(
                            e.text().to_owned(),
                            14.,
                            if e.included { p.text } else { p.muted },
                        )
                        .line_height(px(23.))
                        .whitespace_normal(),
                    ),
            )
            .child(icon(Glyph::ChevronRight, 15.))
    }

    pub(super) fn archive_view(&self, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let header = row()
            .gap(px(12.))
            .mb(px(21.))
            .child(label("报告存档", 25., p.text).font_weight(semibold()))
            .child(label(
                format!("{} 个周期", self.archive.total),
                13.,
                p.muted,
            ))
            .child(gap())
            .child(self.tool(Event::Refresh, Glyph::RefreshCw, "刷新存档", c));
        let mut main = col().flex_1().min_h_0().child(header).child(line(p));
        if self.archive.rows.is_empty() {
            return main.child(
                col()
                    .flex_1()
                    .items_center()
                    .justify_center()
                    .gap(px(14.))
                    .child(label("还没有保存过报告", 18., p.text))
                    .child(label(
                        "每个周期只显示一份报告，不同内容保留在版本记录中。",
                        14.,
                        p.muted,
                    ))
                    .child(self.btn(Event::Go(Page::Report), Glyph::FileText, "撰写报告", c)),
            );
        }
        let mut list = col()
            .id("periods")
            .overflow_y_scroll()
            .min_h_0()
            .flex_1()
            .gap(px(5.));
        for item in &self.archive.rows {
            let title = match item.kind.as_str() {
                "week" => format!("{} – {}", display_date(item.start), display_date(item.end)),
                "month" => format!("{}年{}月", item.start.year(), item.start.month()),
                "quarter" => format!(
                    "{}年 第{}季度",
                    item.start.year(),
                    item.start.month0() / 3 + 1
                ),
                _ => format!("{} 年", item.start.year()),
            };
            list = list.child(
                self.control(Event::Select(item.id), title.clone(), c)
                    .flex_col()
                    .items_start()
                    .gap(px(5.))
                    .w_full()
                    .p(px(13.))
                    .rounded(px(10.))
                    .when(self.selected == Some(item.id), |v| v.bg(p.hover))
                    .child(
                        row()
                            .w_full()
                            .child(label(
                                format!("{} · {}", item.start.year(), kind_name(&item.kind)),
                                12.,
                                p.muted,
                            ))
                            .child(gap())
                            .when(item.versions > 1, |v| {
                                v.child(label(format!("{} 版", item.versions), 12., p.accent))
                            }),
                    )
                    .child(label(title, 14., p.text).font_weight(semibold()))
                    .child(label(
                        format!(
                            "{}  {}",
                            item.created.get(0..10).unwrap_or(""),
                            clock(&item.created)
                        ),
                        12.,
                        p.muted,
                    )),
            );
        }
        let mut left = col()
            .w(px(195.))
            .pr(px(13.))
            .pt(px(16.))
            .h_full()
            .border_r_1()
            .border_color(p.line)
            .child(list);
        if self.archive.total > 10 {
            left = left.child(
                row()
                    .justify_between()
                    .when(self.history_page > 1, |v| {
                        v.child(self.tool(
                            Event::ArchivePage(self.history_page - 1),
                            Glyph::ChevronLeft,
                            "上一页",
                            c,
                        ))
                    })
                    .child(label(format!("第 {} 页", self.history_page), 13., p.muted))
                    .when(self.history_page * 10 < self.archive.total, |v| {
                        v.child(self.tool(
                            Event::ArchivePage(self.history_page + 1),
                            Glyph::ChevronRight,
                            "下一页",
                            c,
                        ))
                    }),
            );
        }
        let mut right = col().flex_1().min_h_0().pt(px(18.)).pl(px(23.)).h_full();
        if let Some(a) = &self.past {
            right = right
                .child(
                    row()
                        .gap(px(4.))
                        .child(label(kind_name(&a.kind), 17., p.text).font_weight(semibold()))
                        .child(gap())
                        .child(self.btn(Event::EditReport, Glyph::Pencil, "继续编辑", c))
                        .child(self.tool(Event::Copy(false), Glyph::Copy, "复制正文", c))
                        .child(self.tool(Event::Export(false), Glyph::FileDown, "导出报告", c)),
                )
                .child(label(period(a.start, a.end), 13., p.muted));
            if a.versions.len() > 1 {
                let pos = a
                    .versions
                    .iter()
                    .position(|v| v.id == a.id)
                    .unwrap_or_default();
                if let Some(v) = a.versions.get(pos) {
                    right = right.child(
                        row()
                            .mt(px(13.))
                            .gap(px(5.))
                            .when(pos + 1 < a.versions.len(), |r| {
                                r.child(self.tool(
                                    Event::Version(a.versions[pos + 1].id),
                                    Glyph::ChevronLeft,
                                    "较早版本",
                                    c,
                                ))
                            })
                            .child(label(
                                format!(
                                    "{}   {}  {}",
                                    if pos == 0 {
                                        "最新版".into()
                                    } else {
                                        format!("第 {} 版", a.versions.len() - pos)
                                    },
                                    v.created.get(0..10).unwrap_or(""),
                                    clock(&v.created)
                                ),
                                13.,
                                p.muted,
                            ))
                            .when(pos > 0, |r| {
                                r.child(self.tool(
                                    Event::Version(a.versions[pos - 1].id),
                                    Glyph::ChevronRight,
                                    "较新版本",
                                    c,
                                ))
                            })
                            .when(pos > 0, |r| {
                                r.child(self.btn(
                                    Event::Version(a.versions[0].id),
                                    Glyph::ClockArrowDown,
                                    "回到最新",
                                    c,
                                ))
                            }),
                    );
                }
            }
            right = right.child(
                col()
                    .id("archive-body")
                    .flex_1()
                    .min_h_0()
                    .overflow_y_scroll()
                    .track_scroll(&self.scroll)
                    .child(self.reader(&a.body, a.start, a.kind == "week", false, c)),
            );
        }
        main = main.child(
            row()
                .flex_1()
                .min_h_0()
                .items_start()
                .child(left)
                .child(right),
        );
        main
    }
}
