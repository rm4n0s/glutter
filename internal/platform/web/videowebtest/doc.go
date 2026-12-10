// Command videowebtest is the program of the browser tests of the web's video player (step 84.3, SPEC §34.3, §34.5). It posts what
// it saw to the test server as a result of kind "video". GLUTTER_VIDEO_MODE says what it does:
//
//   - "play": plays the test video GLUTTER_VIDEO_NAME of internal/videotest as an asset (or the URL GLUTTER_VIDEO_URL) with the
//     renderer GLUTTER_RENDERER ("webgpu", "webgl" or "soft"), as a texture layer that fills the page, reads back every frame
//     that the renderer drew, and runs videotest.Script on the numbers they show (the lines go into the result);
//   - "codecs": asks the browser's canPlayType of each test video and opens each one, muted, to see that it is ready, shows a
//     frame and plays, or which error it gives;
//   - "errors": opens sources that fail (bytes that are no video, a file, a URL that is not there, a video of another origin
//     whose server does not allow it) and one of another origin whose server does;
//   - "gesture": plays a video with sound in a browser that wants a gesture first (the result has the error of the refusal), then
//     plays one with the volume 0, which the browser lets play.
//
// It only does something on the web; elsewhere it says so and exits. It is built by the tests with the web build tool
// (webtool.Build), not run by hand.
//
// Flutter: no counterpart
package main
