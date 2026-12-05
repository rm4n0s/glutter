#[path = "../../meter.rs"]
mod meter;
use eframe::egui;

struct App { scene: String, n: u64, m: meter::Meter }

impl eframe::App for App {
    fn ui(&mut self, ui: &mut egui::Ui, _frame: &mut eframe::Frame) {
        self.m.frame();
        self.n += 1;
        let n = self.n;
        ui.ctx().request_repaint();
        ui.style_mut().spacing.item_spacing = egui::vec2(0.0, 0.0);
        let text = |s: String| egui::Label::new(egui::RichText::new(s).size(14.0)).selectable(false);
        match self.scene.as_str() {
            "cells" => {
                egui::Grid::new("g").min_col_width(104.0).min_row_height(19.0).show(ui, |ui| {
                    for r in 0..40u64 { for c in 0..12u64 { ui.add(text(format!("r{r} c{c} {}", (n * (c + 1) + r) % 10000))); } ui.end_row(); }
                });
            }
            "scroll" => {
                egui::ScrollArea::vertical().vertical_scroll_offset((n * 7 % 390000) as f32).auto_shrink(false).show_rows(ui, 40.0, 10000, |ui, range| {
                    for i in range {
                        let (rect, _) = ui.allocate_exact_size(egui::vec2(ui.available_width(), 40.0), egui::Sense::hover());
                        let mut row = ui.new_child(egui::UiBuilder::new().max_rect(rect).layout(egui::Layout::left_to_right(egui::Align::Center)));
                        row.add_space(8.0);
                        let (sq, _) = row.allocate_exact_size(egui::vec2(24.0, 24.0), egui::Sense::hover());
                        let h = (i as u64 * 2654435761) >> 8;
                        row.painter().rect_filled(sq, 0.0, egui::Color32::from_rgb((h >> 16) as u8, (h >> 8) as u8, h as u8));
                        row.add_space(8.0);
                        row.vertical(|ui| {
                            ui.add(text(format!("Item {i}")));
                            ui.add(egui::Label::new(egui::RichText::new(format!("The second line of item {i}")).size(12.0)).selectable(false));
                        });
                    }
                });
            }
            _ => {
                let (rect, _) = ui.allocate_exact_size(egui::vec2(1200.0, 10.0), egui::Sense::hover());
                let w = 10.0 + 1190.0 * (n % 400) as f32 / 400.0;
                ui.painter().rect_filled(egui::Rect::from_min_size(rect.min, egui::vec2(w, 10.0)), 0.0, egui::Color32::from_rgb(48, 96, 208));
                egui::Grid::new("s").min_col_width(24.0).min_row_height(19.0).show(ui, |ui| {
                    for r in 0..40 { for c in 0..50 { ui.add(text(format!("{}", (r * 50 + c) % 100))); } ui.end_row(); }
                });
            }
        }
    }
}

fn main() {
    let scene = std::env::args().nth(1).unwrap();
    let opts = eframe::NativeOptions { viewport: egui::ViewportBuilder::default().with_inner_size([1280.0, 800.0]), ..Default::default() };
    eframe::run_native("bench", opts, Box::new(|_| Ok(Box::new(App { scene, n: 0, m: Default::default() })))).unwrap();
}
