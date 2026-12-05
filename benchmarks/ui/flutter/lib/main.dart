// The Flutter app of the 2D comparison of docs/BENCHMARKS.md: the same scenes and the same meter as the Glutter app
// (../glutter), and the same code but for the language. benchmarks/README.md says how to build and run it.
import 'dart:ffi';
import 'dart:io';
import 'dart:math';
import 'dart:ui' show FramePhase, FrameTiming;

import 'package:flutter/scheduler.dart';
import 'package:flutter/widgets.dart';

final class Timeval extends Struct {
  @Long()
  external int sec;
  @Long()
  external int usec;
}

final class Rusage extends Struct {
  external Timeval utime;
  external Timeval stime;
  @Array(14)
  external Array<Long> rest;
}

final _libc = DynamicLibrary.process();
final _getrusage = _libc.lookupFunction<Int32 Function(Int32, Pointer<Rusage>), int Function(int, Pointer<Rusage>)>('getrusage');
final _malloc = _libc.lookupFunction<Pointer<Void> Function(IntPtr), Pointer<Void> Function(int)>('malloc');
final Pointer<Rusage> _ru = _malloc(sizeOf<Rusage>()).cast();

double cpuMs() {
  _getrusage(0, _ru);
  final r = _ru.ref;
  return (r.utime.sec + r.stime.sec) * 1000.0 + (r.utime.usec + r.stime.usec) / 1000.0;
}

double rssMb() {
  for (final l in File('/proc/self/status').readAsLinesSync()) {
    if (l.startsWith('VmRSS:')) return double.parse(l.split(RegExp(r'\s+'))[1]) / 1024;
  }
  return 0;
}

// The median, the 99th percentile and the longest of the gaps, by the nearest rank, as the Glutter app computes them.
List<double> frameTimes(List<double> gaps) {
  if (gaps.isEmpty) return [0, 0, 0];
  gaps.sort();
  double rank(double p) => gaps[max((p * gaps.length).ceil(), 1) - 1];
  return [rank(0.5), rank(0.99), gaps.last];
}

class Meter {
  final _clock = Stopwatch()..start();
  int frames = 0, startFrame = 0;
  double began = 0, start = -1, startCpu = 0, first = 0;
  // The times at which the frames of the measurement were presented (rasterFinish), in microseconds.
  final presented = <int>[];

  void timings(List<FrameTiming> timings) {
    if (start < 0) return;
    for (final t in timings) {
      presented.add(t.timestampInMicroseconds(FramePhase.rasterFinish));
    }
  }

  void frame() {
    final now = _clock.elapsedMicroseconds / 1e6;
    if (frames == 0) {
      began = now;
      final ns = double.tryParse(Platform.environment['START_NS'] ?? '') ?? 0;
      first = DateTime.now().microsecondsSinceEpoch / 1000.0 - ns / 1e6;
    }
    frames++;
    if (start < 0) {
      if (now - began > 2) {
        start = now;
        startCpu = cpuMs();
        startFrame = frames;
      }
      return;
    }
    final secs = double.tryParse(Platform.environment['SECS'] ?? '') ?? 5;
    final el = now - start;
    if (el >= secs) {
      final n = frames - startFrame;
      final ft = frameTimes([for (var i = 1; i < presented.length; i++) (presented[i] - presented[i - 1]) / 1000.0]);
      stdout.writeln('RESULT fps=${(n / el).toStringAsFixed(1)} cpu_ms=${((cpuMs() - startCpu) / n).toStringAsFixed(3)} '
          'rss_mb=${rssMb().toStringAsFixed(0)} first_ms=${first.toStringAsFixed(0)} p50_ms=${ft[0].toStringAsFixed(2)} '
          'p99_ms=${ft[1].toStringAsFixed(2)} max_ms=${ft[2].toStringAsFixed(2)}');
      exit(0);
    }
  }
}

final meter = Meter();
const dark = TextStyle(fontSize: 14, color: Color(0xFF202020));
const light = TextStyle(fontSize: 12, color: Color(0xFF707070));

Widget box(double width, double height, [Widget? child]) => SizedBox(width: width, height: height, child: child);

Widget grid(int rows, int cols, double width, String Function(int r, int c) text) => Column(children: [
      for (var r = 0; r < rows; r++)
        Row(children: [for (var c = 0; c < cols; c++) box(width, 19, Text(text(r, c), style: dark, maxLines: 1))]),
    ]);

class App extends StatefulWidget {
  const App(this.scene, {super.key});
  final String scene;
  @override
  State<App> createState() => _AppState();
}

class _AppState extends State<App> with SingleTickerProviderStateMixin {
  late final Ticker ticker;
  final scroll = ScrollController();
  final bar = ValueNotifier<double>(0);
  Widget? still;
  int n = 0;

  @override
  void initState() {
    super.initState();
    SchedulerBinding.instance.addTimingsCallback(meter.timings);
    if (widget.scene.startsWith('static')) still = grid(40, 50, 24, (r, c) => '${(r * 50 + c) % 100}');
    ticker = createTicker((_) {
      meter.frame();
      n++;
      switch (widget.scene) {
        case 'cells':
          setState(() {});
        case 'scroll':
          if (n > 1 && scroll.hasClients) scroll.jumpTo((n * 7 % 390000).toDouble());
        default:
          bar.value = (n % 400) / 400;
      }
    })
      ..start();
  }

  @override
  void dispose() {
    ticker.dispose();
    SchedulerBinding.instance.removeTimingsCallback(meter.timings);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final Widget body;
    switch (widget.scene) {
      case 'cells':
        final k = n;
        body = grid(40, 12, 104, (r, c) => 'r$r c$c ${(k * (c + 1) + r) % 10000}');
      case 'scroll':
        body = ListView.builder(
          controller: scroll,
          itemCount: 10000,
          itemExtent: 40,
          itemBuilder: (_, i) => Row(children: [
            box(8, 1),
            box(24, 24, ColoredBox(color: Color(0xFF000000 | ((i * 2654435761) & 0xFFFFFFFF) >> 8))),
            box(8, 1),
            Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
              Text('Item $i', style: dark),
              Text('The second line of item $i', style: light),
            ]),
          ]),
        );
      default:
        final Widget moving = ValueListenableBuilder<double>(
            valueListenable: bar,
            builder: (_, v, _) => box(1200, 10,
                Align(alignment: Alignment.centerLeft, child: box(10 + 1190 * v, 10, const ColoredBox(color: Color(0xFF3060D0))))),
        );
        body = Column(children: [widget.scene == 'staticrb' ? RepaintBoundary(child: moving) : moving, still!]);
    }
    return Directionality(textDirection: TextDirection.ltr, child: ColoredBox(color: const Color(0xFFFFFFFF), child: body));
  }
}

void main(List<String> args) => runApp(App(args.isEmpty ? 'cells' : args[0]));
