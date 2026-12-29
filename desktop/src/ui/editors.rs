use super::*;

impl Desk {
    fn edit_head(
        &self,
        title: impl Into<SharedString>,
        save: Option<&'static str>,
        c: &mut Context<Self>,
    ) -> Div {
        let p = self.ink();
        row()
            .mb(px(22.))
            .gap(px(7.))
            .child(label(title, 23., p.text).font_weight(semibold()))
            .child(gap())
            .child(self.btn(
                Event::Cancel,
                Glyph::ArrowLeft,
                if save.is_some() { "取消" } else { "返回" },
                c,
            ))
            .when_some(save, |v, name| {
                v.child(self.primary(
                    Event::Save,
                    Glyph::Check,
                    if self.saving { "正在保存" } else { name },
                    c,
                ))
            })
    }

    pub(super) fn write(&self, draft: &ReportDraft, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let title = format!("编辑{}", kind_name(&draft.kind));
        col()
            .flex_1()
            .min_h_0()
            .child(self.edit_head(title, Some("保存到存档"), c))
            .child(
                label(
                    if draft.archived {
                        "内容有改动时才会增加版本，旧稿仍可在存档中查看。"
                    } else {
                        "这里的改动只用于本次存档。要保留每天的修改，请在周报中使用「校订」。"
                    },
                    13.,
                    p.muted,
                )
                .mb(px(16.)),
            )
            .child(
                div()
                    .flex_1()
                    .min_h_0()
                    .text_size(px(15.))
                    .line_height(px(26.))
                    .child(
                        Textarea::new(&self.fields.notes)
                            .h(relative(1.))
                            .aria_label("报告正文")
                            .disabled(self.saving),
                    ),
            )
            .child(
                row()
                    .pt(px(13.))
                    .gap(px(8.))
                    .child(label(format!("{} 起", draft.start), 13., p.muted))
                    .child(gap())
                    .child(self.btn(Event::Copy(false), Glyph::Copy, "复制正文", c))
                    .child(self.btn(Event::Export(false), Glyph::FileDown, "导出", c)),
            )
    }

    pub(super) fn brief(&self, day: Day, daily: &Daily, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let head = self.edit_head(
            format!("{} · 校订小结", display_date(day)),
            Some("保存小结"),
            c,
        );
        let mut content = col()
            .id("daily-editor")
            .flex_1()
            .min_h_0()
            .gap(px(14.))
            .overflow_y_scroll();
        if daily.stale {
            content = content.child(label(
                "工作记录已经变化，请对照最新自动稿复核这份小结。",
                14.,
                p.alert,
            ));
        }
        content = content
            .child(label("本次保存的内容会用于以后生成的周报。", 13., p.muted))
            .child(
                Textarea::new(&self.fields.notes)
                    .h(px(220.))
                    .aria_label("当日小结")
                    .disabled(self.saving),
            );
        if !daily.edited.is_empty() {
            content = content
                .child(
                    row()
                        .gap(px(7.))
                        .child(label("最新自动稿", 15., p.text).font_weight(semibold()))
                        .child(gap())
                        .child(self.btn(Event::Refill, Glyph::ClipboardCopy, "填入自动稿", c))
                        .child(self.btn(Event::Clear, Glyph::Undo, "恢复自动整理", c)),
                )
                .child(
                    col().bg(p.tint).rounded(px(13.)).p(px(19.)).child(
                        label(daily.draft.clone(), 14., p.text)
                            .line_height(px(25.))
                            .whitespace_normal(),
                    ),
                );
        }
        col().flex_1().min_h_0().child(head).child(content)
    }

    pub(super) fn entry_editor(&self, item: Option<&Entry>, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let head = self.edit_head(
            if item.is_some() {
                "校订工作记录"
            } else {
                "补记工作"
            },
            Some("保存记录"),
            c,
        );
        let mut form = col()
            .id("entry-editor")
            .flex_1()
            .min_h_0()
            .overflow_y_scroll()
            .gap(px(16.))
            .pr(px(6.))
            .child(
                row()
                    .gap(px(20.))
                    .items_start()
                    .child(
                        col()
                            .w(px(166.))
                            .gap(px(8.))
                            .child(label("工作日期", 13., p.muted))
                            .child(
                                Input::new(&self.fields.date)
                                    .aria_label("工作日期")
                                    .disabled(item.is_some()),
                            ),
                    )
                    .child(
                        col()
                            .flex_1()
                            .gap(px(8.))
                            .child(label("所属项目", 13., p.muted))
                            .child(Input::new(&self.fields.project).aria_label("所属项目")),
                    ),
            )
            .child(
                col()
                    .gap(px(8.))
                    .child(label("工作内容", 13., p.muted))
                    .child(
                        Textarea::new(&self.fields.notes)
                            .h(px(167.))
                            .aria_label("工作内容"),
                    ),
            );
        if let Some(item) = item {
            form = form
                .child(self.toggle(
                    "include",
                    "纳入工作小结和周期报告",
                    self.fields.included,
                    Event::Include,
                    c,
                ))
                .child(line(p))
                .child(
                    row()
                        .gap(px(12.))
                        .child(label("原始记录", 16., p.text).font_weight(semibold()))
                        .child(
                            label(
                                format!("{}  ·  {}", item.source_name(), item.evidence.repo),
                                13.,
                                p.muted,
                            )
                            .flex_1()
                            .truncate(),
                        ),
                )
                .when(!item.evidence.r#ref.is_empty(), |v| {
                    v.child(label(item.evidence.r#ref.clone(), 13., p.muted))
                })
                .child(
                    label(item.original.clone(), 14., p.text)
                        .line_height(px(24.))
                        .whitespace_normal(),
                );
            if !item.evidence.lines.is_empty() {
                form =
                    form.child(label(
                        if item.source == "git" {
                            "提交正文摘录"
                        } else {
                            "会话结果摘录"
                        },
                        14.,
                        p.muted,
                    ))
                    .child(col().gap(px(10.)).children(
                        item.evidence.lines.iter().map(|s| {
                            label(s.clone(), 14., p.text)
                                .line_height(px(24.))
                                .whitespace_normal()
                        }),
                    ));
            }
        }
        col().flex_1().min_h_0().child(head).child(form)
    }

    pub(super) fn search_view(&self, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let mut list = col()
            .id("search-results")
            .flex_1()
            .min_h_0()
            .overflow_y_scroll()
            .track_scroll(&self.scroll)
            .mt(px(10.));
        if !self.searched {
            list = list
                .child(label("可搜索所有日期的记录，包括已排除的条目。", 13., p.muted).mt(px(5.)))
        } else if self.search.is_empty() {
            list = list.child(label("没有匹配的记录", 14., p.muted).mt(px(12.)))
        }
        for item in &self.search {
            list = list
                .child(
                    div()
                        .id(("hit", item.id as usize))
                        .child(self.entry_row(item, true, c)),
                )
                .child(line(p));
        }
        col()
            .flex_1()
            .min_h_0()
            .child(self.edit_head("搜索工作记录", None, c))
            .child(
                row()
                    .gap(px(10.))
                    .child(
                        div().flex_1().child(
                            Input::new(&self.fields.query)
                                .aria_label("搜索条件")
                                .cleanable(true),
                        ),
                    )
                    .child(self.primary(Event::Find(1), Glyph::Search, "搜索", c)),
            )
            .child(list)
            .when(self.searched, |v| {
                v.child(
                    row()
                        .justify_end()
                        .gap(px(7.))
                        .when(self.search_page > 1, |v| {
                            v.child(self.btn(
                                Event::Find(self.search_page - 1),
                                Glyph::ChevronLeft,
                                "上一页",
                                c,
                            ))
                        })
                        .child(label(format!("第 {} 页", self.search_page), 13., p.muted))
                        .when(self.search.len() == 10, |v| {
                            v.child(self.btn(
                                Event::Find(self.search_page + 1),
                                Glyph::ChevronRight,
                                "下一页",
                                c,
                            ))
                        }),
                )
            })
    }

    pub(super) fn audit_view(&self, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let mut list = col()
            .id("evidence")
            .overflow_y_scroll()
            .track_scroll(&self.scroll)
            .min_h_0()
            .flex_1();
        for (day, items) in self.audit.iter().rev() {
            list = list.child(
                row()
                    .gap(px(10.))
                    .bg(p.tint)
                    .py(px(8.))
                    .px(px(14.))
                    .rounded(px(9.))
                    .child(
                        label(format!("{}  周{}", day, week_day(*day)), 15., p.text)
                            .font_weight(semibold()),
                    )
                    .child(label(format!("{} 条", items.len()), 13., p.muted))
                    .child(gap())
                    .child(self.btn(Event::Day(*day), Glyph::ArrowRight, "查看当天", c)),
            );
            for entry in items {
                list = list.child(
                    col()
                        .gap(px(5.))
                        .py(px(13.))
                        .px(px(14.))
                        .child(label(
                            format!("{}  ·  {}", entry.project, entry.source_name()),
                            13.,
                            p.muted,
                        ))
                        .child(
                            label(entry.subject.clone(), 14., p.text)
                                .whitespace_normal()
                                .line_height(px(24.)),
                        ),
                );
            }
        }
        col()
            .flex_1()
            .min_h_0()
            .child(self.edit_head("核对纳入明细", None, c))
            .child(list)
            .child(row().justify_end().child(self.btn(
                Event::Export(true),
                Glyph::FileOutput,
                "导出完整素材",
                c,
            )))
    }
}
