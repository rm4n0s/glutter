// What the meter of the Flutter app reads of its host on Linux: the CPU time and the memory of the process, the variables
// that the scripts set, and the RESULT line on standard output (main.dart imports host_web.dart instead on the web).
import 'dart:ffi';
import 'dart:io';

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

// The anonymous part of the resident memory and the rest (files and shared memory), in MB, from /proc/self/smaps_rollup,
// as the Glutter app reads them; zeros when a field is missing.
List<double> splitMb() {
  double? rss, anon;
  for (final l in File('/proc/self/smaps_rollup').readAsLinesSync()) {
    final f = l.split(RegExp(r'\s+'));
    if (f.length < 2) continue;
    if (f[0] == 'Rss:') rss = double.tryParse(f[1]);
    if (f[0] == 'Anonymous:') anon = double.tryParse(f[1]);
  }
  if (rss == null || anon == null) return [0, 0];
  return [anon / 1024, (rss - anon) / 1024];
}

String setting(String name) => Platform.environment[name] ?? '';

String scene(List<String> args) => args.isEmpty ? 'cells' : args[0];

void finish(String line) {
  stdout.writeln(line);
  exit(0);
}
