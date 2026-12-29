use super::*;

impl Desk {
    pub(super) fn toggle(
        &self,
        id: &'static str,
        name: &'static str,
        selected: bool,
        event: Event,
        c: &mut Context<Self>,
    ) -> Div {
        row()
            .gap(px(12.))
            .child(label(name, 14., self.ink().text).flex_1())
            .child(
                Switch::new(id)
                    .checked(selected)
                    .accessibility_label(name)
                    .on_change(c.listener(move |s, _, w, c| s.event(event.clone(), w, c))),
            )
    }

    pub(super) fn preferences(&self, cfg: &Config, info: &State, c: &mut Context<Self>) -> Div {
        let p = self.ink();
        let section = |title: &'static str, desc: &'static str, area: Div| {
            div()
                .flex()
                .flex_row()
                .items_start()
                .w_full()
                .gap(px(24.))
                .py(px(22.))
                .border_b_1()
                .border_color(p.line)
                .child(
                    col()
                        .w(relative(0.29))
                        .gap(px(7.))
                        .pt(px(7.))
                        .child(label(title, 16., p.text).font_weight(semibold()))
                        .child(
                            label(desc, 13., p.muted)
                                .whitespace_normal()
                                .line_height(px(21.)),
                        ),
                )
                .child(
                    area.flex_1()
                        .gap(px(14.))
                        .bg(p.tint)
                        .rounded(px(15.))
                        .p(px(18.)),
                )
        };
        let rows = col()
            .child(self.toggle(
                "collect-git",
                "Git 提交",
                !cfg.disable_git,
                Event::ToggleGit,
                c,
            ))
            .child(self.toggle(
                "collect-codex",
                "Codex 会话结果",
                !cfg.disable_codex,
                Event::ToggleCodex,
                c,
            ))
            .child(line(p))
            .child(
                row()
                    .child(label("项目目录", 14., p.text))
                    .child(gap())
                    .child(self.btn(Event::AddRoot, Glyph::FolderPlus, "选择目录", c)),
            )
            .when(cfg.roots.is_empty(), |v| {
                v.child(label("尚未选择目录，目前只保留手工记录。", 13., p.muted))
            })
            .children(cfg.roots.iter().enumerate().map(|(i, path)| {
                row()
                    .gap(px(8.))
                    .child(div().text_color(p.muted).child(icon(Glyph::Folder, 15.)))
                    .child(
                        label(path.clone(), 13., p.text)
                            .flex_1()
                            .min_w_0()
                            .whitespace_normal(),
                    )
                    .child(self.tool(Event::RemoveRoot(i), Glyph::X, "移出采集范围", c))
            }))
            .child(
                col()
                    .gap(px(7.))
                    .child(label("附加 Git 邮箱", 14., p.text))
                    .child(Input::new(&self.fields.emails).aria_label("附加 Git 邮箱")),
            );
        let sync = col()
            .child(
                row()
                    .gap(px(14.))
                    .child(
                        col()
                            .gap(px(8.))
                            .flex_1()
                            .child(label("采集起始日期", 14., p.text))
                            .child(Input::new(&self.fields.from).aria_label("采集起始日期")),
                    )
                    .child(
                        col()
                            .gap(px(8.))
                            .flex_1()
                            .child(label("同步间隔（分钟）", 14., p.text))
                            .child(
                                Input::new(&self.fields.interval).aria_label("同步间隔（分钟）"),
                            ),
                    ),
            )
            .child(label(
                format!(
                    "最近检查   {}   ·   {} 个仓库   {} 个会话",
                    info.time.get(..16).unwrap_or("").replace('T', " "),
                    info.repos,
                    info.sessions
                ),
                13.,
                p.muted,
            ))
            .when(!info.warnings.is_empty(), |v| {
                v.children(info.warnings.iter().map(|s| label(s.clone(), 13., p.alert)))
            });
        let appearance =
            col().child(row().gap(px(5.)).children(
                [("light", "浅色"), ("dark", "深色"), ("system", "跟随系统")].map(|(id, name)| {
                    self.segment(Event::Theme(id), name, cfg.appearance == id, c)
                }),
            ));
        let length = col().child(row().gap(px(5.)).children(LENGTHS.map(|(id, name)| {
            self.segment(Event::SetDefault(id), name, cfg.report_length == id, c)
        })));
        let aliases = col().child(
            Textarea::new(&self.fields.aliases)
                .h(px(136.))
                .aria_label("项目别名"),
        );
        let storage = col()
            .child(
                row()
                    .gap(px(10.))
                    .child(div().text_color(p.muted).child(icon(Glyph::Database, 16.)))
                    .child(label(
                        if info.storage == "sqlite" {
                            "SQLite · 本机存储"
                        } else {
                            "本机存储"
                        },
                        14.,
                        p.text,
                    ))
                    .child(gap())
                    .child(self.btn(Event::ShowFolder, Glyph::FolderOpen, "打开目录", c)),
            )
            .child(row().justify_end().child(self.btn(
                Event::Backup,
                Glyph::DatabaseBackup,
                "备份数据库",
                c,
            )));
        col()
            .flex_1()
            .min_h_0()
            .child(
                row()
                    .gap(px(9.))
                    .mb(px(18.))
                    .child(label("设置", 25., p.text).font_weight(semibold()))
                    .child(gap())
                    .child(self.btn(Event::Cancel, Glyph::Undo, "还原更改", c))
                    .child(self.primary(
                        Event::Save,
                        Glyph::Check,
                        if self.saving {
                            "正在保存"
                        } else {
                            "保存设置"
                        },
                        c,
                    )),
            )
            .child(line(p))
            .child(
                col()
                    .id("settings-list")
                    .overflow_y_scroll()
                    .track_scroll(&self.scroll)
                    .min_h_0()
                    .flex_1()
                    .child(section("外观", "保存后应用到整个工作台。", appearance))
                    .child(section(
                        "周报默认篇幅",
                        "仅影响自动稿，人工校订的小结始终保留原文。",
                        length,
                    ))
                    .child(section(
                        "采集范围",
                        "只读取所选目录中的工作。移除目录或关闭采集后，历史记录仍会保留。",
                        rows,
                    ))
                    .child(section(
                        "自动同步",
                        "按北京时间归档。可设置 1 到 1440 分钟，保存后会重新检查来源。",
                        sync,
                    ))
                    .child(section(
                        "项目别名",
                        "用等号连接仓库目录名和报告中的项目名，每行一组。多个仓库可共用同一名称。",
                        aliases,
                    ))
                    .child(section(
                        "数据与备份",
                        "配置、原始记录和报告均保存在当前设备。",
                        storage,
                    )),
            )
    }
}
