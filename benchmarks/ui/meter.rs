// The meter of the Rust apps of the comparison (egui, iced, gpui); the Glutter, Flutter and GTK apps have the same one and
// print the same RESULT line. The frame times are the times between the calls of frame(), which each app makes once a
// frame, when its toolkit asks it for one: these toolkits give no time of presentation.
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

#[derive(Default)]
pub struct Meter { began: Option<Instant>, frames: u32, start: Option<(Instant, f64, u32)>, first: f64, last: Option<Instant>, gaps: Vec<f64> }

fn cpu_ms() -> f64 {
    unsafe {
        let mut r: libc::rusage = std::mem::zeroed();
        libc::getrusage(libc::RUSAGE_SELF, &mut r);
        (r.ru_utime.tv_sec + r.ru_stime.tv_sec) as f64 * 1000.0 + (r.ru_utime.tv_usec + r.ru_stime.tv_usec) as f64 / 1000.0
    }
}

fn rss_mb() -> f64 {
    std::fs::read_to_string("/proc/self/status").unwrap_or_default().lines().find(|l| l.starts_with("VmRSS:"))
        .and_then(|l| l.split_whitespace().nth(1)).and_then(|v| v.parse::<f64>().ok()).unwrap_or(0.0) / 1024.0
}

// The anonymous part of the resident memory and the rest (files and shared memory), in MB, from /proc/self/smaps_rollup,
// as the Glutter app reads them; zeros when a field is missing.
fn split_mb() -> (f64, f64) {
    let text = std::fs::read_to_string("/proc/self/smaps_rollup").unwrap_or_default();
    let field = |name: &str| text.lines().find(|l| l.starts_with(name))
        .and_then(|l| l.split_whitespace().nth(1)).and_then(|v| v.parse::<f64>().ok());
    match (field("Rss:"), field("Anonymous:")) {
        (Some(rss), Some(anon)) => (anon / 1024.0, (rss - anon) / 1024.0),
        _ => (0.0, 0.0),
    }
}

// The median, the 99th percentile and the longest of the gaps, by the nearest rank, as the Glutter app computes them.
fn frame_times(mut gaps: Vec<f64>) -> (f64, f64, f64) {
    if gaps.is_empty() { return (0.0, 0.0, 0.0); }
    gaps.sort_by(|a, b| a.partial_cmp(b).unwrap());
    let rank = |p: f64| gaps[((p * gaps.len() as f64).ceil() as usize).max(1) - 1];
    (rank(0.5), rank(0.99), gaps[gaps.len() - 1])
}

impl Meter {
    pub fn frame(&mut self) {
        let now = Instant::now();
        let began = *self.began.get_or_insert_with(|| {
            let ns: f64 = std::env::var("START_NS").ok().and_then(|v| v.parse().ok()).unwrap_or(0.0);
            self.first = SystemTime::now().duration_since(UNIX_EPOCH).unwrap().as_nanos() as f64 / 1e6 - ns / 1e6;
            now
        });
        self.frames += 1;
        match self.start {
            None => if now - began > Duration::from_secs(2) { self.start = Some((now, cpu_ms(), self.frames)) },
            Some((at, cpu, frame)) => {
                if let Some(last) = self.last { self.gaps.push((now - last).as_secs_f64() * 1000.0); }
                let secs: f64 = std::env::var("SECS").ok().and_then(|v| v.parse().ok()).unwrap_or(5.0);
                let el = (now - at).as_secs_f64();
                if el >= secs {
                    let n = (self.frames - frame) as f64;
                    let (p50, p99, max) = frame_times(std::mem::take(&mut self.gaps));
                    let (anon, file) = split_mb();
                    println!("RESULT fps={:.1} cpu_ms={:.3} rss_mb={:.0} anon_mb={:.1} file_mb={:.1} first_ms={:.0} p50_ms={:.2} p99_ms={:.2} max_ms={:.2}",
                        n / el, (cpu_ms() - cpu) / n, rss_mb(), anon, file, self.first, p50, p99, max);
                    std::process::exit(0);
                }
            }
        }
        self.last = Some(now);
    }
}
