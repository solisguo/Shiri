//! Optional local UI regression run. Only the isolated preview service is accepted.
use crate::{
    model::{Day, Page, shift_day, today},
    state::{Desk, Event},
};
use gpui_kit::*;
use std::{path::PathBuf, time::Duration};

pub fn check(path: PathBuf, view: Entity<Desk>, w: &mut Window, c: &mut App) {
    assert!(cfg!(debug_assertions) && option_env!("SHIRI_PREVIEW").is_some());
    std::fs::create_dir_all(&path).expect("visual test output directory");
    let anchor = std::env::var("SHIRI_DAY")
        .ok()
        .and_then(|s| s.parse::<Day>().ok())
        .unwrap_or_else(today);
    let actions = vec![
        ("report", Some(Event::Go(Page::Report))),
        ("more", Some(Event::More)),
        ("write", Some(Event::EditReport)),
        ("", Some(Event::Cancel)),
        ("records", Some(Event::Day(anchor))),
        ("brief", Some(Event::Brief(anchor))),
        ("", Some(Event::Cancel)),
        ("manual", Some(Event::Entry(None))),
        ("", Some(Event::Cancel)),
        ("search", Some(Event::Search)),
        ("settings", Some(Event::Go(Page::Settings))),
        ("archive", Some(Event::Go(Page::Archive))),
        ("", Some(Event::Go(Page::Report))),
        ("audit", Some(Event::Audit)),
        ("", Some(Event::Cancel)),
        ("last-week", Some(Event::Move(-1))),
        ("quarter", Some(Event::Kind("quarter"))),
        ("", Some(Event::Kind("week"))),
        ("previous-day", Some(Event::Day(shift_day(anchor, -1)))),
    ];
    w.spawn(c, async move |c| {
        for (name, event) in actions {
            let ready = |view: &Desk, _: &App| !view.loading;
            for _ in 0..100 {
                if view.read_with(c, ready) {
                    break;
                }
                c.background_executor()
                    .timer(Duration::from_millis(90))
                    .await;
            }
            let _ = c.update(|w, c| {
                view.update(c, |s, c| {
                    if name == "report" {
                        s.date = anchor
                    }
                    if let Some(event) = event {
                        s.event(event, w, c);
                    }
                });
            });
            for _ in 0..100 {
                c.background_executor()
                    .timer(Duration::from_millis(60))
                    .await;
                if view.read_with(c, ready) {
                    break;
                }
            }
            if name.is_empty() {
                continue;
            }
            let _ = c.update(|w, c| {
                let desk = view.read(c);
                assert!(!desk.loading, "timeout in {name}");
                assert!(desk.failure.is_empty(), "{} on {name}", desk.failure);
                w.draw(c).clear(c);
                let image = w.render_to_image().expect("draw application scene");
                image.save(path.join(format!("{name}.png"))).expect("PNG");
                eprintln!("Rendered {name}");
            });
        }
        let _ = c.update(|w, _| w.remove_window());
    })
    .detach();
}
