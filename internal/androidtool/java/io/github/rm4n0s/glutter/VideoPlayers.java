package io.github.rm4n0s.glutter;

import android.content.Context;
import android.graphics.ImageFormat;
import android.graphics.Rect;
import android.media.AudioAttributes;
import android.media.Image;
import android.media.ImageReader;
import android.media.MediaCodecList;
import android.media.MediaDataSource;
import android.media.MediaExtractor;
import android.media.MediaFormat;
import android.media.MediaPlayer;
import android.media.PlaybackParams;
import android.net.Uri;
import android.os.Handler;
import android.os.HandlerThread;
import android.util.Log;
import android.util.SparseArray;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;

/**
 * The video players of the video package (video.go in internal/platform/android, step 84.4): a
 * {@link MediaPlayer} for each, which decodes and plays the sound, with its picture going to the
 * surface of an {@link ImageReader} whose images (YUV 4:2:0) Go converts into frames ({@code
 * Native.videoFrame}). Go sends the commands ({@code GlutterActivity.command}, operations 39 to 46)
 * and gets the events in {@code Native.videoEvent}. Everything runs on one thread of its own, in
 * order, and needs no activity.
 *
 * <p>Ports: nothing; Flutter's video_player_android uses ExoPlayer into a texture of the engine,
 * which Glutter does not have.
 */
final class VideoPlayers {
  private static final String TAG = "GlutterJava";

  /** The operations of GlutterActivity.command (video.go): {@code a} is the number of the player. */
  static final int OP_OPEN = 39;

  static final int OP_PLAY = 40;
  static final int OP_PAUSE = 41;
  static final int OP_SEEK = 42;
  static final int OP_LOOP = 43;
  static final int OP_VOLUME = 44;
  static final int OP_SPEED = 45;
  static final int OP_CLOSE = 46;

  /** The kinds of a source of OP_OPEN ({@code b}). */
  private static final int SOURCE_ASSET = 1;

  private static final int SOURCE_NETWORK = 2;
  private static final int SOURCE_FILE = 3;

  /** The kinds of Native.videoEvent (video.go). */
  private static final int EVENT_READY = 1;

  private static final int EVENT_PLAYING = 2;
  private static final int EVENT_BUFFERING = 3;
  private static final int EVENT_BUFFERED = 4;
  private static final int EVENT_ENDED = 5;
  private static final int EVENT_UNSUPPORTED = 6;
  private static final int EVENT_OPEN_FAILED = 7;
  private static final int EVENT_PLAYBACK_FAILED = 8;
  private static final int EVENT_POSITION = 9;

  private static Handler handler;
  private static final SparseArray<Player> PLAYERS = new SparseArray<>();

  private VideoPlayers() {}

  private static synchronized Handler handler() {
    if (handler == null) {
      HandlerThread thread = new HandlerThread("glutter-video");
      thread.start();
      handler = new Handler(thread.getLooper());
    }
    return handler;
  }

  /** Does an operation on the thread of the players; it returns at once. */
  static void command(
      final Context context, final int op, final long a, final long b, final byte[] bytes) {
    handler()
        .post(
            new Runnable() {
              @Override
              public void run() {
                int id = (int) a;
                if (op == OP_OPEN) {
                  Player p = new Player(id);
                  PLAYERS.put(id, p);
                  p.open(context, (int) b, bytes);
                  return;
                }
                Player p = PLAYERS.get(id);
                if (p == null) {
                  return;
                }
                switch (op) {
                  case OP_PLAY:
                    p.play();
                    break;
                  case OP_PAUSE:
                    p.pause();
                    break;
                  case OP_SEEK:
                    p.seek(b);
                    break;
                  case OP_LOOP:
                    p.setLooping(b != 0);
                    break;
                  case OP_VOLUME:
                    p.setVolume(b / 1e6f);
                    break;
                  case OP_SPEED:
                    p.setSpeed(b / 1e6f);
                    break;
                  case OP_CLOSE:
                    PLAYERS.remove(id);
                    p.close();
                    break;
                  default:
                    break;
                }
              }
            });
  }

  private static void event(int id, int kind, long a, long b, long c, String text) {
    Native.videoEvent(
        id, kind, a, b, c, text == null ? new byte[0] : text.getBytes(StandardCharsets.UTF_8));
  }

  /** The source of an asset: its bytes, in memory. */
  private static final class BytesSource extends MediaDataSource {
    private final byte[] data;
    private final int off;
    private final int len;

    BytesSource(byte[] data, int off, int len) {
      this.data = data;
      this.off = off;
      this.len = len;
    }

    @Override
    public int readAt(long position, byte[] buffer, int offset, int size) {
      if (position >= len) {
        return -1;
      }
      int n = (int) Math.min(size, len - position);
      System.arraycopy(data, off + (int) position, buffer, offset, n);
      return n;
    }

    @Override
    public long getSize() {
      return len;
    }

    @Override
    public void close() {}
  }

  /** One player, used on the thread of the players only. */
  private static final class Player
      implements MediaPlayer.OnPreparedListener,
          MediaPlayer.OnCompletionListener,
          MediaPlayer.OnErrorListener,
          MediaPlayer.OnInfoListener,
          MediaPlayer.OnBufferingUpdateListener,
          MediaPlayer.OnSeekCompleteListener,
          ImageReader.OnImageAvailableListener {
    private final int id;
    private MediaPlayer mp;
    private ImageReader reader;
    private boolean prepared;
    private boolean closed;
    private boolean playing;
    private boolean looping;
    private boolean local;
    private float volume = 1;
    private float speed = 1;
    private long pendingSeek = -1;
    private long durationMs;
    private int rotation;
    private float frameRate;

    Player(int id) {
      this.id = id;
    }

    /**
     * Opens the source: the fields of {@code bytes} (four bytes of length, big-endian, then the
     * bytes) are the name and the data of an asset, the URL and its headers' names and values, or
     * the path of a file.
     */
    void open(Context context, int kind, byte[] bytes) {
      int[] at = {0};
      MediaExtractor ex = new MediaExtractor();
      String name;
      MediaDataSource asset = null;
      Map<String, String> headers = new HashMap<>();
      try {
        name = field(bytes, at);
        switch (kind) {
          case SOURCE_ASSET:
            {
              int n = length(bytes, at);
              asset = new BytesSource(bytes, at[0], n);
              ex.setDataSource(asset);
              local = true;
              break;
            }
          case SOURCE_NETWORK:
            while (at[0] < bytes.length) {
              String k = field(bytes, at);
              headers.put(k, field(bytes, at));
            }
            ex.setDataSource(name, headers);
            break;
          case SOURCE_FILE:
            ex.setDataSource(name);
            local = true;
            break;
          default:
            event(id, EVENT_OPEN_FAILED, 0, 0, 0, "source");
            return;
        }
      } catch (IOException | RuntimeException e) {
        ex.release();
        event(id, EVENT_OPEN_FAILED, 0, 0, 0, e.toString());
        return;
      }
      // Each track needs a decoder of the phone: MediaPlayer would only fail at the start, without
      // the codec.
      int width = 0;
      int height = 0;
      String missing = null;
      boolean video = false;
      MediaCodecList codecs = new MediaCodecList(MediaCodecList.REGULAR_CODECS);
      for (int i = 0; i < ex.getTrackCount(); i++) {
        MediaFormat f = ex.getTrackFormat(i);
        String mime = f.getString(MediaFormat.KEY_MIME);
        if (mime == null || !(mime.startsWith("video/") || mime.startsWith("audio/"))) {
          continue;
        }
        if (mime.startsWith("video/")) {
          video = true;
          width = f.containsKey(MediaFormat.KEY_WIDTH) ? f.getInteger(MediaFormat.KEY_WIDTH) : 0;
          height = f.containsKey(MediaFormat.KEY_HEIGHT) ? f.getInteger(MediaFormat.KEY_HEIGHT) : 0;
          if (f.containsKey(MediaFormat.KEY_ROTATION)) {
            rotation = f.getInteger(MediaFormat.KEY_ROTATION);
          }
          if (f.containsKey(MediaFormat.KEY_DURATION)) {
            durationMs = f.getLong(MediaFormat.KEY_DURATION) / 1000;
          }
          frameRate = frameRateOf(f);
          if (frameRate <= 0) {
            frameRate = measuredFrameRate(ex, i);
          }
        }
        if (codecs.findDecoderForFormat(f) == null && missing == null) {
          missing = mime;
        }
      }
      ex.release();
      if (missing != null) {
        event(id, EVENT_UNSUPPORTED, 0, 0, 0, missing);
        return;
      }
      if (!video || width <= 0 || height <= 0) {
        event(id, EVENT_UNSUPPORTED, 0, 0, 0, "");
        return;
      }
      reader = ImageReader.newInstance(width, height, ImageFormat.YUV_420_888, 3);
      reader.setOnImageAvailableListener(this, handler());
      mp = new MediaPlayer();
      mp.setAudioAttributes(
          new AudioAttributes.Builder()
              .setUsage(AudioAttributes.USAGE_MEDIA)
              .setContentType(AudioAttributes.CONTENT_TYPE_MOVIE)
              .build());
      mp.setOnPreparedListener(this);
      mp.setOnCompletionListener(this);
      mp.setOnErrorListener(this);
      mp.setOnInfoListener(this);
      mp.setOnBufferingUpdateListener(this);
      mp.setOnSeekCompleteListener(this);
      mp.setSurface(reader.getSurface());
      try {
        switch (kind) {
          case SOURCE_ASSET:
            mp.setDataSource(asset);
            break;
          case SOURCE_NETWORK:
            mp.setDataSource(context, Uri.parse(name), headers);
            break;
          default:
            mp.setDataSource(name);
            break;
        }
        mp.prepareAsync();
      } catch (IOException | RuntimeException e) {
        event(id, EVENT_OPEN_FAILED, 0, 0, 0, e.toString());
        return;
      }
    }

    /** The frame rate of a video track, or 0 when the container does not say. */
    private static float frameRateOf(MediaFormat f) {
      if (!f.containsKey(MediaFormat.KEY_FRAME_RATE)) {
        return 0;
      }
      try {
        return f.getInteger(MediaFormat.KEY_FRAME_RATE);
      } catch (ClassCastException e) {
        return f.getFloat(MediaFormat.KEY_FRAME_RATE);
      }
    }

    /**
     * The frame rate of a video track that does not say it (WebM): from the smallest step between
     * the times of its first samples, which come in decoding order. 0 when there are too few.
     */
    private static float measuredFrameRate(MediaExtractor ex, int track) {
      ex.selectTrack(track);
      long[] times = new long[16];
      int n = 0;
      while (n < times.length && ex.getSampleTrackIndex() == track) {
        times[n++] = ex.getSampleTime();
        if (!ex.advance()) {
          break;
        }
      }
      ex.unselectTrack(track);
      java.util.Arrays.sort(times, 0, n);
      long step = Long.MAX_VALUE;
      for (int i = 1; i < n; i++) {
        long d = times[i] - times[i - 1];
        if (d > 0 && d < step) {
          step = d;
        }
      }
      return step == Long.MAX_VALUE ? 0 : 1e6f / step;
    }

    /**
     * Seeks to the frame that shows the time. SEEK_CLOSEST shows the first frame at or after its
     * time, so the time goes back to the start of its frame when the frame rate is known: the frame
     * that the time falls in is shown, as ExoPlayer's exact seek of Flutter's player does.
     */
    private void seekTo(long ms) {
      if (frameRate > 0) {
        long frame = (long) Math.floor(ms * frameRate / 1000.0 + 1e-6);
        ms = (long) Math.floor(frame * 1000.0 / frameRate);
      }
      mp.seekTo(ms, MediaPlayer.SEEK_CLOSEST);
    }

    /** Reads a field's length. */
    private static int length(byte[] b, int[] at) throws IOException {
      if (at[0] + 4 > b.length) {
        throw new IOException("the fields are cut short");
      }
      int n = ByteBuffer.wrap(b, at[0], 4).getInt();
      at[0] += 4;
      if (n < 0 || n > b.length - at[0]) {
        throw new IOException("the fields are cut short");
      }
      return n;
    }

    private static String field(byte[] b, int[] at) throws IOException {
      int n = length(b, at);
      String s = new String(b, at[0], n, StandardCharsets.UTF_8);
      at[0] += n;
      return s;
    }

    @Override
    public void onPrepared(MediaPlayer m) {
      if (closed) {
        return;
      }
      prepared = true;
      mp.setLooping(looping);
      mp.setVolume(volume, volume);
      int w = mp.getVideoWidth();
      int h = mp.getVideoHeight();
      long d = mp.getDuration();
      if (d > 0) {
        durationMs = d;
      }
      event(id, EVENT_READY, w, h, durationMs, Integer.toString(rotation));
      if (local) {
        event(id, EVENT_BUFFERED, 100, durationMs, 0, null);
      }
      // MediaPlayer shows no picture before the start; a seek shows the frame of its place.
      long to = pendingSeek >= 0 ? pendingSeek : 0;
      pendingSeek = -1;
      seekTo(to);
      if (playing) {
        start();
      }
    }

    private void start() {
      if (speed != 1) {
        // A speed set on a player that is paused starts it.
        mp.setPlaybackParams(new PlaybackParams().setSpeed(speed));
      } else {
        mp.start();
      }
    }

    void play() {
      playing = true;
      if (prepared) {
        start();
      }
      event(id, EVENT_PLAYING, 1, 0, 0, null);
    }

    void pause() {
      playing = false;
      if (prepared && mp.isPlaying()) {
        mp.pause();
      }
      event(id, EVENT_PLAYING, 0, 0, 0, null);
      if (prepared) {
        event(id, EVENT_POSITION, mp.getCurrentPosition(), 0, 0, null);
      }
    }

    void seek(long micros) {
      if (!prepared) {
        pendingSeek = micros / 1000;
        return;
      }
      seekTo(micros / 1000);
    }

    void setLooping(boolean v) {
      looping = v;
      if (prepared) {
        mp.setLooping(v);
      }
    }

    void setVolume(float v) {
      volume = v;
      if (mp != null) {
        mp.setVolume(v, v);
      }
    }

    void setSpeed(float v) {
      if (v <= 0) {
        return;
      }
      speed = v;
      if (prepared && mp.isPlaying()) {
        mp.setPlaybackParams(new PlaybackParams().setSpeed(v));
      }
    }

    void close() {
      closed = true;
      if (mp != null) {
        mp.release();
        mp = null;
      }
      if (reader != null) {
        reader.close();
        reader = null;
      }
    }

    @Override
    public void onImageAvailable(ImageReader r) {
      Image img;
      try {
        img = r.acquireLatestImage();
      } catch (IllegalStateException e) {
        return;
      }
      if (img == null) {
        return;
      }
      try {
        if (closed || mp == null) {
          return;
        }
        Image.Plane[] planes = img.getPlanes();
        if (planes.length < 3) {
          return;
        }
        Rect crop = img.getCropRect();
        Native.videoFrame(
            id,
            mp.getCurrentPosition(),
            crop.width(),
            crop.height(),
            crop.left,
            crop.top,
            planes[0].getBuffer(),
            planes[0].getRowStride(),
            planes[0].getPixelStride(),
            planes[1].getBuffer(),
            planes[2].getBuffer(),
            planes[1].getRowStride(),
            planes[1].getPixelStride());
      } catch (IllegalStateException e) {
        Log.w(TAG, "video: a frame could not be read", e);
      } finally {
        img.close();
      }
    }

    @Override
    public void onCompletion(MediaPlayer m) {
      if (closed) {
        return;
      }
      playing = false;
      event(id, EVENT_POSITION, durationMs, 0, 0, null);
      event(id, EVENT_ENDED, 0, 0, 0, null);
    }

    @Override
    public boolean onError(MediaPlayer m, int what, int extra) {
      if (closed) {
        return true;
      }
      int kind = prepared ? EVENT_PLAYBACK_FAILED : EVENT_OPEN_FAILED;
      if (extra == MediaPlayer.MEDIA_ERROR_UNSUPPORTED) {
        kind = EVENT_UNSUPPORTED;
      }
      event(id, kind, what, extra, 0, null);
      return true;
    }

    @Override
    public boolean onInfo(MediaPlayer m, int what, int extra) {
      if (closed) {
        return false;
      }
      if (what == MediaPlayer.MEDIA_INFO_BUFFERING_START) {
        event(id, EVENT_BUFFERING, 1, 0, 0, null);
      } else if (what == MediaPlayer.MEDIA_INFO_BUFFERING_END) {
        event(id, EVENT_BUFFERING, 0, 0, 0, null);
      }
      return false;
    }

    @Override
    public void onBufferingUpdate(MediaPlayer m, int percent) {
      if (!closed && !local) {
        event(id, EVENT_BUFFERED, percent, durationMs, 0, null);
      }
    }

    @Override
    public void onSeekComplete(MediaPlayer m) {
      if (!closed && mp != null) {
        event(id, EVENT_POSITION, mp.getCurrentPosition(), 0, 0, null);
      }
    }
  }
}
