// The GTK 4 app of the 2D comparison of docs/BENCHMARKS.md: the same scenes and the same meter as the Glutter app (../glutter).
// It needs only the GTK 4 library, not its development files, so the functions it calls are declared here; build.sh links it.
// The frame times are the times between the frame clock's frames (gdk_frame_clock_get_frame_time), as GTK presents them.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/resource.h>
#include <time.h>
#include <math.h>

typedef void *P;
extern P gtk_application_new(const char *, int);
extern unsigned long g_signal_connect_data(P, const char *, P, P, P, int);
extern int g_application_run(P, int, char **);
extern P gtk_application_window_new(P);
extern void gtk_window_set_default_size(P, int, int);
extern void gtk_window_set_child(P, P);
extern void gtk_window_present(P);
extern P gtk_grid_new(void);
extern void gtk_grid_attach(P, P, int, int, int, int);
extern P gtk_label_new(const char *);
extern void gtk_label_set_text(P, const char *);
extern void gtk_label_set_xalign(P, float);
extern void gtk_widget_set_size_request(P, int, int);
extern void gtk_widget_set_valign(P, int);
extern void gtk_widget_set_vexpand(P, int);
extern unsigned gtk_widget_add_tick_callback(P, P, P, P);
extern P gtk_scrolled_window_new(void);
extern void gtk_scrolled_window_set_child(P, P);
extern P gtk_scrolled_window_get_vadjustment(P);
extern void gtk_adjustment_set_value(P, double);
extern P gtk_signal_list_item_factory_new(void);
extern void gtk_list_item_set_child(P, P);
extern P gtk_list_item_get_child(P);
extern unsigned gtk_list_item_get_position(P);
extern P gtk_list_view_new(P, P);
extern P gtk_no_selection_new(P);
extern P gtk_string_list_new(const char *const *);
extern P gtk_box_new(int, int);
extern void gtk_box_append(P, P);
extern P gtk_widget_get_first_child(P);
extern P gtk_widget_get_next_sibling(P);
extern void gtk_widget_set_css_classes(P, const char *const *);
extern void gtk_widget_add_css_class(P, const char *);
extern P gtk_css_provider_new(void);
extern void gtk_css_provider_load_from_string(P, const char *);
extern void gtk_style_context_add_provider_for_display(P, P, unsigned);
extern P gdk_display_get_default(void);
extern long long gdk_frame_clock_get_frame_time(P);

static const char *scene;
static int frames, start_frame, n;
static double began, start, start_cpu, first;
static P labels[40][12], scroll_adj, bar;
static double gaps[1 << 16];
static int ngaps;
static long long last_us;

static int cmp(const void *a, const void *b) { double x = *(const double *)a, y = *(const double *)b; return x < y ? -1 : x > y; }
// The median, the 99th percentile and the longest of the gaps, by the nearest rank, as the Glutter app computes them.
static double rank(double p) { int i = (int)ceil(p * ngaps); return gaps[(i < 1 ? 1 : i) - 1]; }

static double now_s(void) { struct timespec t; clock_gettime(CLOCK_MONOTONIC, &t); return t.tv_sec + t.tv_nsec / 1e9; }
static double cpu_ms(void) {
	struct rusage r; getrusage(RUSAGE_SELF, &r);
	return (r.ru_utime.tv_sec + r.ru_stime.tv_sec) * 1000.0 + (r.ru_utime.tv_usec + r.ru_stime.tv_usec) / 1000.0;
}
static double rss_mb(void) {
	char l[256]; double kb = 0; FILE *f = fopen("/proc/self/status", "r");
	while (f && fgets(l, sizeof l, f)) if (!strncmp(l, "VmRSS:", 6)) kb = atof(l + 6);
	if (f) fclose(f);
	return kb / 1024;
}
/* The anonymous part of the resident memory and the rest (files and shared memory), in MB, from /proc/self/smaps_rollup,
   as the Glutter app reads them; zeros when a field is missing. */
static void split_mb(double *anon, double *file) {
	char l[256]; double rss = -1, an = -1; FILE *f = fopen("/proc/self/smaps_rollup", "r");
	while (f && fgets(l, sizeof l, f)) {
		if (!strncmp(l, "Rss:", 4)) rss = atof(l + 4);
		else if (!strncmp(l, "Anonymous:", 10)) an = atof(l + 10);
	}
	if (f) fclose(f);
	*anon = *file = 0;
	if (rss >= 0 && an >= 0) { *anon = an / 1024; *file = (rss - an) / 1024; }
}
static void frame(long long frame_us) {
	double t = now_s();
	if (!frames) {
		struct timespec w; clock_gettime(CLOCK_REALTIME, &w);
		const char *ns = getenv("START_NS");
		began = t; first = w.tv_sec * 1000.0 + w.tv_nsec / 1e6 - (ns ? atof(ns) / 1e6 : 0);
	}
	frames++;
	if (!start) {
		if (t - began > 2) { start = t; start_cpu = cpu_ms(); start_frame = frames; last_us = frame_us; }
		return;
	}
	if (ngaps < (int)(sizeof gaps / sizeof *gaps) && frame_us > last_us) gaps[ngaps++] = (frame_us - last_us) / 1000.0;
	last_us = frame_us;
	double el = t - start, want = atof(getenv("SECS") ? getenv("SECS") : "5");
	if (el >= want) {
		double k = frames - start_frame;
		double p50 = 0, p99 = 0, mx = 0;
		if (ngaps) { qsort(gaps, ngaps, sizeof *gaps, cmp); p50 = rank(0.5); p99 = rank(0.99); mx = gaps[ngaps - 1]; }
		double anon, file; split_mb(&anon, &file);
		printf("RESULT fps=%.1f cpu_ms=%.3f rss_mb=%.0f anon_mb=%.1f file_mb=%.1f first_ms=%.0f p50_ms=%.2f p99_ms=%.2f max_ms=%.2f\n", k / el, (cpu_ms() - start_cpu) / k, rss_mb(), anon, file, first, p50, p99, mx);
		fflush(stdout);
		_Exit(0);
	}
}

static int tick(P w, P clock, P data) {
	(void)w; (void)data;
	frame(gdk_frame_clock_get_frame_time(clock));
	n++;
	char b[64];
	if (!strcmp(scene, "cells")) {
		for (int r = 0; r < 40; r++) for (int c = 0; c < 12; c++) { snprintf(b, sizeof b, "r%d c%d %d", r, c, (n * (c + 1) + r) % 10000); gtk_label_set_text(labels[r][c], b); }
	} else if (!strcmp(scene, "scroll")) {
		gtk_adjustment_set_value(scroll_adj, n * 7 % 390000);
	} else {
		gtk_widget_set_size_request(bar, 10 + 1190 * (n % 400) / 400, 10);
	}
	return 1;
}

static P label(const char *s, int w, int h) { P l = gtk_label_new(s); gtk_label_set_xalign(l, 0); gtk_widget_set_size_request(l, w, h); return l; }

static void setup(P f, P item, P d) {
	(void)f; (void)d;
	P row = gtk_box_new(0, 8), sq = gtk_box_new(0, 0), col = gtk_box_new(1, 0);
	gtk_widget_set_size_request(row, -1, 40);
	gtk_widget_set_size_request(sq, 24, 24);
	gtk_widget_set_valign(sq, 3);
	gtk_widget_set_valign(col, 3);
	P a = label("", -1, -1), b = label("", -1, -1);
	gtk_widget_add_css_class(b, "small");
	gtk_box_append(col, a); gtk_box_append(col, b);
	gtk_box_append(row, sq); gtk_box_append(row, col);
	gtk_list_item_set_child(item, row);
}
static void bind(P f, P item, P d) {
	(void)f; (void)d;
	unsigned i = gtk_list_item_get_position(item);
	P sq = gtk_widget_get_first_child(gtk_list_item_get_child(item)), col = gtk_widget_get_next_sibling(sq), a = gtk_widget_get_first_child(col);
	char t[64], c[8];
	snprintf(c, sizeof c, "c%u", i % 16);
	const char *cl[] = {c, NULL};
	gtk_widget_set_css_classes(sq, cl);
	snprintf(t, sizeof t, "Item %u", i); gtk_label_set_text(a, t);
	snprintf(t, sizeof t, "The second line of item %u", i); gtk_label_set_text(gtk_widget_get_next_sibling(a), t);
}

static void activate(P app, P d) {
	(void)d;
	char css[2048] = "window { background: #fff; color: #202020; } label { font-size: 14px; } .small { font-size: 12px; color: #707070; } .bar { background: #3060d0; } listview > row { padding: 0 8px; min-height: 40px; }\n";
	for (int i = 0; i < 16; i++) snprintf(css + strlen(css), sizeof css - strlen(css), ".c%d { background: #%06x; }\n", i, (i * 1193047 * 7 + 0x305070) & 0xffffff);
	P prov = gtk_css_provider_new();
	gtk_css_provider_load_from_string(prov, css);
	gtk_style_context_add_provider_for_display(gdk_display_get_default(), prov, 600);
	P win = gtk_application_window_new(app), body;
	gtk_window_set_default_size(win, 1280, 800);
	char b[64];
	if (!strcmp(scene, "cells")) {
		body = gtk_grid_new();
		for (int r = 0; r < 40; r++) for (int c = 0; c < 12; c++) gtk_grid_attach(body, labels[r][c] = label("", 104, 19), c, r, 1, 1);
	} else if (!strcmp(scene, "scroll")) {
		const char **s = calloc(10001, sizeof *s);
		for (int i = 0; i < 10000; i++) s[i] = "";
		P fac = gtk_signal_list_item_factory_new();
		g_signal_connect_data(fac, "setup", (P)setup, NULL, NULL, 0);
		g_signal_connect_data(fac, "bind", (P)bind, NULL, NULL, 0);
		body = gtk_scrolled_window_new();
		gtk_scrolled_window_set_child(body, gtk_list_view_new(gtk_no_selection_new(gtk_string_list_new(s)), fac));
		scroll_adj = gtk_scrolled_window_get_vadjustment(body);
	} else {
		body = gtk_box_new(1, 0);
		P line = gtk_box_new(0, 0), grid = gtk_grid_new();
		bar = gtk_box_new(0, 0);
		gtk_widget_add_css_class(bar, "bar");
		gtk_widget_set_size_request(bar, 10, 10);
		gtk_box_append(line, bar);
		for (int r = 0; r < 40; r++) for (int c = 0; c < 50; c++) { snprintf(b, sizeof b, "%d", (r * 50 + c) % 100); gtk_grid_attach(grid, label(b, 24, 19), c, r, 1, 1); }
		gtk_box_append(body, line); gtk_box_append(body, grid);
	}
	gtk_window_set_child(win, body);
	gtk_widget_add_tick_callback(win, (P)tick, NULL, NULL);
	gtk_window_present(win);
}

int main(int argc, char **argv) {
	scene = argc > 1 ? argv[1] : "cells";
	P app = gtk_application_new("bench.gtk", 1 << 5);
	g_signal_connect_data(app, "activate", (P)activate, NULL, NULL, 0);
	return g_application_run(app, 1, argv);
}
