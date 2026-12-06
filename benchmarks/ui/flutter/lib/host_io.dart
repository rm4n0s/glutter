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

String setting(String name) => Platform.environment[name] ?? '';

String scene(List<String> args) => args.isEmpty ? 'cells' : args[0];

void finish(String line) {
  stdout.writeln(line);
  exit(0);
}
