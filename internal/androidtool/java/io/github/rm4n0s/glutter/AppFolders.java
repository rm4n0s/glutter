package io.github.rm4n0s.glutter;

import android.content.Context;
import android.os.Environment;
import android.util.Log;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.nio.charset.StandardCharsets;

/**
 * The folders of the app for the pathprovider package (paths.go in internal/platform/android, step
 * 80.1). Go sends a command ({@code GlutterActivity.command}, operation 31) and gets the answer in
 * {@code Native.desktopResult}, as the desktop services do. It needs no activity: the app's context
 * knows the folders. Everything here runs on the main thread.
 *
 * <p>Ports: path_provider_android (flutter/packages, BSD-3-Clause,
 * lib/src/path_provider_android_real.dart), which makes the same calls through JNI; changed.
 */
final class AppFolders {
  private static final String TAG = "GlutterJava";

  /** The operation of GlutterActivity.command (paths.go). */
  static final int OP_FOLDERS = 31;

  /** The answers of {@code Native.desktopResult}. */
  private static final int ANSWER_OK = 0;

  private static final int ANSWER_FAILED = 1;

  private AppFolders() {}

  /** Does the operation: {@code a} is the number of the request. */
  static void command(Context context, int op, long a) {
    int request = (int) a;
    if (op != OP_FOLDERS) {
      return;
    }
    if (context == null) {
      answer(request, ANSWER_FAILED, "no context".getBytes(StandardCharsets.UTF_8));
      return;
    }
    try {
      answer(request, ANSWER_OK, folders(context));
    } catch (RuntimeException e) {
      Log.w(TAG, "the folders of the app could not be read", e);
      answer(request, ANSWER_FAILED, String.valueOf(e).getBytes(StandardCharsets.UTF_8));
    }
  }

  /**
   * The folders, as fields of a four-byte big-endian length and that many bytes of UTF-8: the files
   * folder (application support), the cache folder (cache and temporary), the {@code app_flutter}
   * folder (documents, {@code getDir("flutter")} as path_provider_android has it), the external
   * files folder, the first external downloads folder that is mounted (both empty when no shared storage is
   * mounted), then each external cache folder.
   */
  static byte[] folders(Context context) {
    ByteArrayOutputStream out = new ByteArrayOutputStream();
    field(out, path(context.getFilesDir()));
    field(out, path(context.getCacheDir()));
    field(out, path(context.getDir("flutter", Context.MODE_PRIVATE)));
    field(out, path(context.getExternalFilesDir(null)));
    String download = "";
    File[] downloads = context.getExternalFilesDirs(Environment.DIRECTORY_DOWNLOADS);
    if (downloads != null) {
      for (File f : downloads) {
        if (f != null) {
          download = path(f);
          break;
        }
      }
    }
    field(out, download);
    File[] caches = context.getExternalCacheDirs();
    if (caches != null) {
      for (File f : caches) {
        if (f != null) {
          field(out, path(f));
        }
      }
    }
    return out.toByteArray();
  }

  private static String path(File f) {
    return f == null ? "" : f.getAbsolutePath();
  }

  private static void field(ByteArrayOutputStream out, String s) {
    byte[] b = s.getBytes(StandardCharsets.UTF_8);
    out.write((b.length >>> 24) & 0xff);
    out.write((b.length >>> 16) & 0xff);
    out.write((b.length >>> 8) & 0xff);
    out.write(b.length & 0xff);
    out.write(b, 0, b.length);
  }

  private static void answer(int request, int code, byte[] text) {
    Native.desktopResult(request, code, text);
  }
}
