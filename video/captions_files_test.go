package video

// The files of the captions tests, copied from the tests of Flutter's video_player package (BSD-3-Clause).

const fileValidVttWithMetadata = `WEBVTT Kind: captions; Language: en

REGION
id:bill
width:40%
lines:3
regionanchor:100%,100%
viewportanchor:90%,90%
scroll:up

NOTE
This file was written by Jill. I hope
you enjoy reading it. Some things to
bear in mind:
- I was lip-reading, so the cues may
not be 100% accurate
- I didn’t pay too close attention to
when the cues should start or end.

1
00:01.000 --> 00:02.500
<v Roger Bingham>We are in New York City
`

const fileValidVttWithMultiline = `WEBVTT

2
00:02.800 --> 00:03.283
— It will perforate your stomach.
— You could die.

`

const fileValidVttWithMultilineWithoutIdentifier = `WEBVTT

00:02.800 --> 00:03.283
— It will perforate your stomach.
— You could die.

`

const fileValidVttWithStyles = `WEBVTT

00:05.200 --> 00:06.000 align:start size:50%
<v Roger Bingham><i>You know I'm so excited my glasses are falling off here.</i>

00:00:06.050 --> 00:00:06.150
<v Roger Bingham><i>I have a different time!</i>

00:06.200 --> 00:06.900
<c.yellow.bg_blue>This is yellow text on a blue background</c>

`

const fileValidVttWithSubtitlingFeatures = `WEBVTT

test
00:00.000 --> 00:02.000
This is a test.

Slide 1
00:00:00.000 --> 00:00:10.700
Title Slide

crédit de transcription
00:04.000 --> 00:05.000
Transcrit par Célestes™

`

const fileValidVttWithHours = `WEBVTT

test
00:00:01.000 --> 00:00:02.000
This is a test.

`

const fileInvalidSeconds = `WEBVTT

60:00:000.000 --> 60:02:000.000
This is a test.

`

const fileInvalidMinutes = `WEBVTT

60:60:00.000 --> 60:70:00.000
This is a test.

`

const fileInvalidHours = `WEBVTT

5:00:00.000 --> 5:02:00.000
This is a test.

`

const fileTimeComponentTooLong = `WEBVTT

60:00:00:00.000 --> 60:02:00:00.000
This is a test.

`

const fileTimeComponentTooShort = `WEBVTT

60:00.000 --> 60:02.000
This is a test.

`

const fileValidVttWithoutHours = `WEBVTT

00:03.000 --> 00:04.000
This is a test.

`

const fileMalformedvtt = `
WEBVTT Kind: captions; Language: en

00:09.000--> 00:11.430
<Test>This one should be ignored because the arrow needs a space.

00:13.000 --> 00:16.000
<Test>Valid

00:16.000 --> 00:8.000
<Test>This one should be ignored because the time is missing a digit.

`

const fileValidsubrip = `1
00:00:06,000 --> 00:00:12,074
This is a test file

2
00:01:54,724 --> 00:01:56,760
- Hello.
- Yes?

3
00:01:56,884 --> 00:01:58,954
These are more test lines
Yes, these are more test lines.

4
01:01:59,084 --> 01:02:01,552
- [ Machinery Beeping ]
- I'm not sure what that was,

`

const fileMalformedsubrip = `1
00:00:06,000--> 00:00:12,074
This one should be ignored because the
arrow needs a space.

2
00:00:15,000 --> 00:00:17,074
This one is valid

3
00:01:54,724 --> 00:01:6,760
This one should be ignored because the
ned time is missing a digit.
`
