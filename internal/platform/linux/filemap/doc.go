// Package filemap maps files into memory, read-only, for the font files of the text engine (step 73.6,
// SPEC §15): the tables of a face are then parts of the file's pages, which the kernel shares with every
// process that maps the file and can drop and read again, and not copies in the Go heap. Linux and Android.
//
// Flutter: no counterpart
package filemap
