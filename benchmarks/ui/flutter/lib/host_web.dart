// What the meter of the Flutter app reads of its host in a browser: no CPU time and no memory of a process (0, as the Glutter
// app reports on the web), the settings from the page's query (?scene=cells&SECS=4, the names of the scripts' variables), and
// the RESULT line posted to the path of the query's glutter_report, where the driver of benchmarks/ui/web waits for it.
import 'dart:js_interop';

@JS('fetch')
external JSPromise<JSAny?> _fetch(JSString url, JSAny init);

@JS('console.log')
external void _log(JSString text);

double cpuMs() => 0;

double rssMb() => 0;

List<double> splitMb() => [0, 0];

String setting(String name) => Uri.base.queryParameters[name] ?? '';

String scene(List<String> args) => setting('scene').isEmpty ? 'cells' : setting('scene');

bool _done = false;

void finish(String line) {
  if (_done) return;
  _done = true;
  _log(line.toJS);
  final report = setting('glutter_report');
  if (report.isEmpty) return;
  final body = '{"kind":"cmp","data":{"line":"$line"}}';
  _fetch(report.toJS, {'method': 'POST', 'headers': {'Content-Type': 'application/json'}, 'body': body}.jsify()!);
}
