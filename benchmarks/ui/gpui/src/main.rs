#[path = "../../meter.rs"]
mod meter;
use gpui::*;

struct Bench { scene: String, n: u64, m: meter::Meter, list: UniformListScrollHandle }

fn cells(rows: u64, cols: u64, w: f32, f: impl Fn(u64, u64) -> String) -> Div {
    div().flex().flex_col().children((0..rows).map(|r| div().flex().children((0..cols).map(|c| div().w(px(w)).h(px(19.)).text_size(px(14.)).whitespace_nowrap().child(f(r, c))).collect::<Vec<_>>())).collect::<Vec<_>>())
}

impl Render for Bench {
    fn render(&mut self, window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        self.m.frame();
        self.n += 1;
        let n = self.n;
        window.request_animation_frame();
        let root = div().size_full().bg(rgb(0xffffff)).text_color(rgb(0x202020));
        match self.scene.as_str() {
            "cells" => root.child(cells(40, 12, 104., |r, c| format!("r{r} c{c} {}", (n * (c + 1) + r) % 10000))),
            "scroll" => {
                self.list.0.borrow().base_handle.set_offset(point(px(0.), px(-((n * 7 % 390000) as f32))));
                root.child(uniform_list("list", 10000, cx.processor(|_, range: std::ops::Range<usize>, _, _| {
                    range.map(|i| {
                        let h = ((i as u64 * 2654435761) >> 8) as u32 & 0xffffff;
                        div().h(px(40.)).pl(px(8.)).flex().items_center().gap(px(8.)).child(div().size(px(24.)).bg(rgb(h)))
                            .child(div().flex().flex_col().child(div().text_size(px(14.)).line_height(px(18.)).child(format!("Item {i}")))
                                .child(div().text_size(px(12.)).line_height(px(16.)).text_color(rgb(0x707070)).child(format!("The second line of item {i}"))))
                    }).collect::<Vec<_>>()
                })).track_scroll(self.list.clone()).h_full())
            }
            _ => root.child(div().h(px(10.)).w(px(10. + 1190. * (n % 400) as f32 / 400.)).bg(rgb(0x3060d0)))
                .child(cells(40, 50, 24., |r, c| format!("{}", (r * 50 + c) % 100))),
        }
    }
}

fn main() {
    let scene = std::env::args().nth(1).unwrap();
    Application::new().run(move |cx: &mut App| {
        let bounds = Bounds::centered(None, size(px(1280.), px(800.)), cx);
        cx.open_window(WindowOptions { window_bounds: Some(WindowBounds::Windowed(bounds)), ..Default::default() },
            |_, cx| cx.new(|_| Bench { scene, n: 0, m: Default::default(), list: UniformListScrollHandle::new() })).unwrap();
    });
}
