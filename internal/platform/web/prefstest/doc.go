// Command prefstest is the program of the browser tests of package prefs (step 80.2). GLUTTER_PREFS_MODE says what it does:
//
//   - "keep": on the first load it puts values into localStorage as shared_preferences_web writes them (a Flutter app's settings),
//     reads them through prefs.Async, writes one value of each type, and loads the page again with GLUTTER_PREFS_PHASE=read; on the
//     second load it reads every setting and posts what it found as a result of kind "prefs";
//   - "refused": makes localStorage throw, as a browser in private mode does, and posts the tags and routes of the errors.
//
// It only does something on the web; elsewhere it says so and exits. It is built by the tests with the web build tool
// (webtool.Build), not run by hand.
//
// Flutter: no counterpart
package main
