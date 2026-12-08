// Command secrettest is the program of the browser tests of package securestorage on the web (step 81.3): it calls every method of
// securestorage.Of in the page, posts the tag and the route of each error as a result of kind "secrets", and the number of items of
// localStorage and sessionStorage after the calls, which must not have changed (no secret falls back to the page's storage).
//
// It only does something on the web; elsewhere it says so and exits. It is built by the tests with the web build tool
// (webtool.Build), not run by hand.
//
// Flutter: no counterpart
package main
