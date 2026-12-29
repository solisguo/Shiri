#![cfg_attr(windows, windows_subsystem = "windows")]

mod model;
mod platform;
mod service;
mod state;
mod ui;
#[cfg(feature = "visual-tests")]
mod visual;

use gpui_kit::{
    self as gpui,
    component::{self, input},
    prelude::*,
    *,
};
use state::{Desk, Event};
use std::borrow::Cow;

gpui::actions!(
    shiri,
    [
        Close,
        OpenSettings,
        Save,
        Find,
        Sync,
        NewRecord,
        ReportPage,
        RecordsPage,
        ArchivePage
    ]
);

fn main() {
    gpui::application()
        .with_assets(gpui::assets::AllAssets)
        .run(|cx| {
            gpui::init(cx);

            component::set_locale("zh-CN");
            if let Err(e) = cx
                .text_system()
                .add_fonts(vec![Cow::Borrowed(include_bytes!(
                    "../../web/fonts/InstrumentSans.ttf"
                ))])
            {
                eprintln!("无法加载英文字体，{e}");
            }
            macro_rules! shortcut {
                ($key:literal) => {
                    if cfg!(target_os = "macos") {
                        concat!("cmd-", $key)
                    } else {
                        concat!("ctrl-", $key)
                    }
                };
            }
            cx.bind_keys([
                KeyBinding::new(shortcut!("q"), Close, None),
                KeyBinding::new(shortcut!("w"), Close, None),
                KeyBinding::new(shortcut!(","), OpenSettings, None),
                KeyBinding::new(shortcut!("s"), Save, None),
                KeyBinding::new(shortcut!("f"), Find, None),
                KeyBinding::new(shortcut!("r"), Sync, None),
                KeyBinding::new(shortcut!("n"), NewRecord, None),
                KeyBinding::new(shortcut!("1"), ReportPage, None),
                KeyBinding::new(shortcut!("2"), RecordsPage, None),
                KeyBinding::new(shortcut!("3"), ArchivePage, None),
            ]);
            cx.set_menus([
                Menu::new("Shiri").items([
                    MenuItem::action("设置…", OpenSettings),
                    MenuItem::separator(),
                    MenuItem::action("退出 Shiri", Close),
                ]),
                Menu::new("文件").items([
                    MenuItem::action("补记工作", NewRecord),
                    MenuItem::action("保存", Save),
                    MenuItem::action("立即同步", Sync),
                ]),
                Menu::new("编辑").items([
                    MenuItem::action("撤销", input::Undo),
                    MenuItem::action("重做", input::Redo),
                    MenuItem::separator(),
                    MenuItem::action("剪切", input::Cut),
                    MenuItem::action("复制", input::Copy),
                    MenuItem::action("粘贴", input::Paste),
                    MenuItem::action("全选", input::SelectAll),
                ]),
                Menu::new("前往").items([
                    MenuItem::action("工作报告", ReportPage),
                    MenuItem::action("工作记录", RecordsPage),
                    MenuItem::action("报告存档", ArchivePage),
                    MenuItem::action("搜索记录", Find),
                ]),
            ]);
            cx.on_window_closed(|cx, _| {
                if cx.windows().is_empty() {
                    cx.quit();
                }
            })
            .detach();
            let frame = size(px(1140.), px(775.));
            #[cfg(feature = "visual-tests")]
            let frame = if std::env::var_os("SHIRI_SMALL").is_some() {
                size(px(900.), px(615.))
            } else {
                frame
            };
            let bounds = Bounds::centered(None, frame, cx);
            let opts = WindowOptions {
                window_bounds: Some(WindowBounds::Windowed(bounds)),
                window_min_size: Some(size(px(900.), px(615.))),
                titlebar: Some(TitlebarOptions {
                    title: Some("Shiri".into()),
                    appears_transparent: cfg!(target_os = "macos"),
                    traffic_light_position: Some(point(px(19.), px(18.))),
                }),
                ..Default::default()
            };
            let opening = gpui::open_window(opts, cx, |w, cx| {
                let view = cx.new(|cx| Desk::new(w, cx));

                #[cfg(feature = "visual-tests")]
                if let Ok(path) = std::env::var("SHIRI_RENDER") {
                    visual::check(path.into(), view.clone(), w, cx);
                }
                let weak = view.downgrade();
                w.on_window_should_close(cx, move |w, c| {
                    if weak
                        .read_with(c, |s, c| s.unsaved(c) || s.saving)
                        .unwrap_or(false)
                    {
                        let _ = weak.update(c, |s, c| s.event(Event::Close, w, c));
                        return false;
                    }
                    true
                });
                w.activate_window();
                cx.activate(true);
                view
            });
            cx.spawn(async move |cx| {
                if let Err(error) = opening.await {
                    eprintln!("Shiri 无法打开窗口，{error:#}");
                    cx.update(|cx| cx.quit());
                }
            })
            .detach();
        });
    platform::shutdown();
}
