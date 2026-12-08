package io.github.rm4n0s.glutter;

import android.content.Context;
import android.content.SharedPreferences;
import android.util.Base64;
import android.util.Log;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.ObjectInputStream;
import java.io.ObjectStreamClass;
import java.math.BigInteger;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.JSONArray;

/**
 * The settings of the prefs package (prefs.go in internal/platform/android, step 80.2): the
 * SharedPreferences named FlutterSharedPreferences, with the encodings of shared_preferences_android's
 * store, so that the settings a Flutter app wrote are read. Go sends a command ({@code
 * GlutterActivity.command}, operations 32 to 34) and gets the answer in {@code
 * Native.desktopResult}. The work runs on a thread of its own, in order, and needs no activity.
 *
 * <p>Ports: shared_preferences_android (flutter/packages, BSD-3-Clause,
 * LegacySharedPreferencesPlugin.kt and SharedPreferencesPlugin.kt); changed.
 */
final class Preferences {
  private static final String TAG = "GlutterJava";

  /** The operations of GlutterActivity.command (prefs.go). */
  static final int OP_ALL = 32;

  static final int OP_SET = 33;
  static final int OP_REMOVE = 34;

  private static final int ANSWER_OK = 0;
  private static final int ANSWER_FAILED = 1;

  /** The name of the store and the prefixes of the values of shared_preferences_android. */
  static final String NAME = "FlutterSharedPreferences";

  static final String LIST_PREFIX = "VGhpcyBpcyB0aGUgcHJlZml4IGZvciBhIGxpc3Qu";
  static final String JSON_LIST_PREFIX = LIST_PREFIX + "!";
  static final String DOUBLE_PREFIX = "VGhpcyBpcyB0aGUgcHJlZml4IGZvciBEb3VibGUu";
  static final String BIG_INTEGER_PREFIX = "VGhpcyBpcyB0aGUgcHJlZml4IGZvciBCaWdJbnRlZ2Vy";

  private static final ExecutorService WORKER = Executors.newSingleThreadExecutor();

  private Preferences() {}

  /** Does an operation: {@code a} is the number of the request, {@code bytes} its fields. */
  static void command(final Context context, final int op, final long a, final byte[] bytes) {
    final int request = (int) a;
    if (context == null) {
      answer(request, ANSWER_FAILED, "no context".getBytes(StandardCharsets.UTF_8));
      return;
    }
    WORKER.execute(
        new Runnable() {
          @Override
          public void run() {
            try {
              SharedPreferences prefs = context.getSharedPreferences(NAME, Context.MODE_PRIVATE);
              switch (op) {
                case OP_ALL:
                  answer(request, ANSWER_OK, all(prefs));
                  break;
                case OP_SET:
                  set(request, prefs, fields(bytes));
                  break;
                case OP_REMOVE:
                  remove(request, prefs, fields(bytes));
                  break;
                default:
                  break;
              }
            } catch (RuntimeException e) {
              Log.w(TAG, "the settings could not be read or written", e);
              answer(request, ANSWER_FAILED, String.valueOf(e).getBytes(StandardCharsets.UTF_8));
            }
          }
        });
  }

  /**
   * Every value, as fields of three: the key, the type ("b", "i", "d", "s" or "j" for a list as JSON)
   * and the value as text. A value of another type is left out.
   */
  static byte[] all(SharedPreferences prefs) {
    ByteArrayOutputStream out = new ByteArrayOutputStream();
    for (Map.Entry<String, ?> e : prefs.getAll().entrySet()) {
      Object v = e.getValue();
      String type;
      String text;
      if (v instanceof Boolean) {
        type = "b";
        text = ((Boolean) v) ? "1" : "0";
      } else if (v instanceof Long || v instanceof Integer) {
        type = "i";
        text = String.valueOf(((Number) v).longValue());
      } else if (v instanceof Float) {
        type = "d";
        text = String.valueOf(((Float) v).doubleValue());
      } else if (v instanceof Set) {
        type = "j";
        text = new JSONArray(new ArrayList<Object>((Set<?>) v)).toString();
      } else if (v instanceof String) {
        String s = (String) v;
        if (s.startsWith(JSON_LIST_PREFIX)) {
          type = "j";
          text = s.substring(JSON_LIST_PREFIX.length());
        } else if (s.startsWith(LIST_PREFIX)) {
          List<String> list = decodeList(s.substring(LIST_PREFIX.length()));
          if (list == null) {
            continue;
          }
          type = "j";
          text = new JSONArray(list).toString();
        } else if (s.startsWith(BIG_INTEGER_PREFIX)) {
          type = "i";
          text = new BigInteger(s.substring(BIG_INTEGER_PREFIX.length()), Character.MAX_RADIX).toString();
        } else if (s.startsWith(DOUBLE_PREFIX)) {
          type = "d";
          text = s.substring(DOUBLE_PREFIX.length());
        } else {
          type = "s";
          text = s;
        }
      } else {
        continue;
      }
      field(out, e.getKey());
      field(out, type);
      field(out, text);
    }
    return out.toByteArray();
  }

  /** Writes one value: the fields are the key, the type and the value as text. */
  private static void set(int request, SharedPreferences prefs, List<String> f) {
    if (f.size() != 3) {
      answer(request, ANSWER_FAILED, "the command has not three fields".getBytes(StandardCharsets.UTF_8));
      return;
    }
    String key = f.get(0);
    String text = f.get(2);
    SharedPreferences.Editor editor = prefs.edit();
    switch (f.get(1)) {
      case "b":
        editor.putBoolean(key, text.equals("1"));
        break;
      case "i":
        editor.putLong(key, Long.parseLong(text));
        break;
      case "d":
        editor.putString(key, DOUBLE_PREFIX + Double.toString(Double.parseDouble(text)));
        break;
      case "s":
        editor.putString(key, text);
        break;
      case "j":
        editor.putString(key, JSON_LIST_PREFIX + text);
        break;
      default:
        answer(request, ANSWER_FAILED, ("no such type " + f.get(1)).getBytes(StandardCharsets.UTF_8));
        return;
    }
    commit(request, editor);
  }

  /** Removes the keys of the fields. */
  private static void remove(int request, SharedPreferences prefs, List<String> keys) {
    SharedPreferences.Editor editor = prefs.edit();
    for (String key : keys) {
      editor.remove(key);
    }
    commit(request, editor);
  }

  private static void commit(int request, SharedPreferences.Editor editor) {
    if (editor.commit()) {
      answer(request, ANSWER_OK, new byte[0]);
    } else {
      answer(request, ANSWER_FAILED, "SharedPreferences could not write its file".getBytes(StandardCharsets.UTF_8));
    }
  }

  /**
   * A list of an older shared_preferences_android: a serialized java.util.List of strings in Base64,
   * read with only the classes such a list has. Null when it cannot be read.
   */
  private static List<String> decodeList(String encoded) {
    try {
      ObjectInputStream in = new ListInputStream(new ByteArrayInputStream(Base64.decode(encoded, 0)));
      Object o = in.readObject();
      if (!(o instanceof List)) {
        return null;
      }
      List<String> out = new ArrayList<>();
      for (Object item : (List<?>) o) {
        if (!(item instanceof String)) {
          return null;
        }
        out.add((String) item);
      }
      return out;
    } catch (IOException | ClassNotFoundException | IllegalArgumentException e) {
      Log.w(TAG, "a list of the settings could not be read", e);
      return null;
    }
  }

  /** Reads only lists and strings (StringListObjectInputStream of shared_preferences_android). */
  private static final class ListInputStream extends ObjectInputStream {
    ListInputStream(InputStream in) throws IOException {
      super(in);
    }

    @Override
    protected Class<?> resolveClass(ObjectStreamClass desc) throws IOException, ClassNotFoundException {
      String name = desc.getName();
      if (name.equals("java.util.ArrayList")
          || name.equals("java.util.LinkedList")
          || name.equals("java.util.Arrays$ArrayList")
          || name.equals("java.util.Collections$UnmodifiableRandomAccessList")
          || name.equals("java.util.Collections$UnmodifiableList")
          || name.equals("java.util.Collections$UnmodifiableCollection")
          || name.equals("java.lang.String")
          || name.equals("[Ljava.lang.Object;")
          || name.equals("[Ljava.lang.String;")) {
        return super.resolveClass(desc);
      }
      throw new ClassNotFoundException("not a class of a list of strings: " + name);
    }
  }

  /** The fields of a command: a four-byte big-endian length and that many bytes of UTF-8 each. */
  static List<String> fields(byte[] bytes) {
    List<String> out = new ArrayList<>();
    ByteBuffer b = ByteBuffer.wrap(bytes == null ? new byte[0] : bytes);
    while (b.remaining() >= 4) {
      int n = b.getInt();
      if (n < 0 || n > b.remaining()) {
        break;
      }
      byte[] f = new byte[n];
      b.get(f);
      out.add(new String(f, StandardCharsets.UTF_8));
    }
    return out;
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
