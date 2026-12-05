#[path = "../../meter.rs"]
mod meter;
use iced::widget::{column, container, operation, row, scrollable, text, Column, Row, Space};
use iced::{window, Color, Element, Length, Subscription, Task};

struct App { scene: String, n: u64, m: meter::Meter }
#[derive(Debug, Clone)]
enum Msg { Frame }

fn update(a: &mut App, _: Msg) -> Task<Msg> {
    a.m.frame();
    a.n += 1;
    if a.scene == "scroll" {
        return operation::scroll_to("list", scrollable::AbsoluteOffset { x: 0.0, y: (a.n * 7 % 390000) as f32 });
    }
    Task::none()
}

fn cells<'a>(rows: u64, cols: u64, w: f32, f: impl Fn(u64, u64) -> String) -> Element<'a, Msg> {
    Column::with_children((0..rows).map(|r| Row::with_children((0..cols).map(|c| text(f(r, c)).size(14).width(w).height(19).into())).into())).into()
}

fn square<'a>(w: f32, h: f32, c: Color) -> Element<'a, Msg> {
    container(Space::new()).width(w).height(h).style(move |_| container::background(c)).into()
}

fn view(a: &App) -> Element<'_, Msg> {
    let n = a.n;
    match a.scene.as_str() {
        "cells" => cells(40, 12, 104.0, |r, c| format!("r{r} c{c} {}", (n * (c + 1) + r) % 10000)),
        "scroll" => {
            // iced builds every row of a list, so the app builds only those in view, between two spaces.
            let first = (n * 7 % 390000) / 40;
            let last = (first + 22).min(10000);
            let rows = (first..last).map(|i| {
                let h = (i * 2654435761) >> 8;
                container(row![Space::new().width(8), square(24.0, 24.0, Color::from_rgb8((h >> 16) as u8, (h >> 8) as u8, h as u8)), Space::new().width(8),
                    column![text(format!("Item {i}")).size(14), text(format!("The second line of item {i}")).size(12)]].align_y(iced::Center)).height(40).into()
            });
            let list = column![Space::new().height((first * 40) as f32), Column::with_children(rows), Space::new().height(((10000 - last) * 40) as f32)].width(Length::Fill);
            scrollable(list).id("list").into()
        }
        _ => column![square(10.0 + 1190.0 * (n % 400) as f32 / 400.0, 10.0, Color::from_rgb8(48, 96, 208)), cells(40, 50, 24.0, |r, c| format!("{}", (r * 50 + c) % 100))].into(),
    }
}

fn main() -> iced::Result {
    iced::application(|| App { scene: std::env::args().nth(1).unwrap(), n: 0, m: Default::default() }, update, view)
        .subscription(|_| -> Subscription<Msg> { window::frames().map(|_| Msg::Frame) })
        .window_size((1280.0, 800.0)).run()
}
