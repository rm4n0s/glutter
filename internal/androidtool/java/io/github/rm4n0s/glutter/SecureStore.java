package io.github.rm4n0s.glutter;

import android.content.Context;
import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import android.util.Log;
import java.io.ByteArrayOutputStream;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.KeyStore;
import java.util.Arrays;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

/**
 * The secret store of the securestorage package (securestore.go in internal/platform/android, step
 * 81.2): values encrypted with an AES-256-GCM key that the Android Keystore keeps (in hardware where
 * the phone has it; no user authentication is asked), each with its own nonce, in the app's
 * SharedPreferences named glutter_secure_storage, which the manifest's data extraction rules keep out
 * of backups and transfers. An entry is named by Go (the item's attributes); the name is also the
 * additional data of the encryption, so an entry cannot be moved under another name. Go sends a
 * command ({@code GlutterActivity.command}, operations 35 to 38) and gets the answer in {@code
 * Native.desktopResult}. The work runs on a thread of its own, in order, and needs no activity.
 */
final class SecureStore {
  private static final String TAG = "GlutterJava";

  /** The operations of GlutterActivity.command (securestore.go). */
  static final int OP_NAMES = 35;

  static final int OP_GET = 36;
  static final int OP_PUT = 37;
  static final int OP_DELETE = 38;

  private static final int ANSWER_OK = 0;
  private static final int ANSWER_FAILED = 1;

  /** The SharedPreferences of the values and the alias of the key in the Android Keystore. */
  static final String NAME = "glutter_secure_storage";

  static final String KEY_ALIAS = "glutter_secure_storage_key";
  private static final String KEYSTORE = "AndroidKeyStore";
  private static final String TRANSFORMATION = "AES/GCM/NoPadding";
  private static final int TAG_BITS = 128;

  private static final ExecutorService WORKER = Executors.newSingleThreadExecutor();

  private SecureStore() {}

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
              List<String> f = Preferences.fields(bytes);
              switch (op) {
                case OP_NAMES:
                  names(request, prefs);
                  break;
                case OP_GET:
                  get(request, prefs, f);
                  break;
                case OP_PUT:
                  put(request, prefs, f);
                  break;
                case OP_DELETE:
                  delete(request, prefs, f);
                  break;
                default:
                  break;
              }
            } catch (GeneralSecurityException | RuntimeException e) {
              // The message names the failure, never a value.
              Log.w(TAG, "the secret store failed: " + e.getClass().getName());
              answer(request, ANSWER_FAILED, e.getClass().getName().getBytes(StandardCharsets.UTF_8));
            }
          }
        });
  }

  /** The names of every entry, as fields. */
  private static void names(int request, SharedPreferences prefs) {
    ByteArrayOutputStream out = new ByteArrayOutputStream();
    for (String name : prefs.getAll().keySet()) {
      field(out, name);
    }
    answer(request, ANSWER_OK, out.toByteArray());
  }

  /**
   * The value of the entry named by the field, in Base64: the answer is "1" and the value, or "0" when
   * there is none. An entry that cannot be decrypted (its key was lost, or it was copied from another
   * phone) is removed and is none.
   */
  private static void get(int request, SharedPreferences prefs, List<String> f)
      throws GeneralSecurityException {
    if (f.size() != 1) {
      answer(request, ANSWER_FAILED, "the command has not one field".getBytes(StandardCharsets.UTF_8));
      return;
    }
    String name = f.get(0);
    String stored = prefs.getString(name, null);
    ByteArrayOutputStream out = new ByteArrayOutputStream();
    if (stored == null) {
      field(out, "0");
      answer(request, ANSWER_OK, out.toByteArray());
      return;
    }
    byte[] plain;
    try {
      byte[] sealed = Base64.decode(stored, Base64.NO_WRAP);
      if (sealed.length < 12 + TAG_BITS / 8) {
        throw new IllegalArgumentException("an entry shorter than a nonce and a tag");
      }
      SecretKey key = existingKey();
      if (key == null) {
        throw new GeneralSecurityException("the key of the store is gone");
      }
      Cipher cipher = Cipher.getInstance(TRANSFORMATION);
      cipher.init(Cipher.DECRYPT_MODE, key, new GCMParameterSpec(TAG_BITS, sealed, 0, 12));
      cipher.updateAAD(name.getBytes(StandardCharsets.UTF_8));
      plain = cipher.doFinal(sealed, 12, sealed.length - 12);
    } catch (GeneralSecurityException | IllegalArgumentException e) {
      Log.w(TAG, "a secret could not be decrypted and is removed: " + e.getClass().getName());
      if (!prefs.edit().remove(name).commit()) {
        Log.w(TAG, "the secret that could not be decrypted could not be removed");
      }
      field(out, "0");
      answer(request, ANSWER_OK, out.toByteArray());
      return;
    }
    field(out, "1");
    field(out, Base64.encodeToString(plain, Base64.NO_WRAP));
    Arrays.fill(plain, (byte) 0);
    answer(request, ANSWER_OK, out.toByteArray());
  }

  /** Encrypts and keeps a value: the fields are the name and the value in Base64. */
  private static void put(int request, SharedPreferences prefs, List<String> f)
      throws GeneralSecurityException {
    if (f.size() != 2) {
      answer(request, ANSWER_FAILED, "the command has not two fields".getBytes(StandardCharsets.UTF_8));
      return;
    }
    String name = f.get(0);
    byte[] plain = Base64.decode(f.get(1), Base64.NO_WRAP);
    Cipher cipher = Cipher.getInstance(TRANSFORMATION);
    // The Keystore makes the nonce: a key that requires randomized encryption takes none from the app.
    cipher.init(Cipher.ENCRYPT_MODE, key());
    cipher.updateAAD(name.getBytes(StandardCharsets.UTF_8));
    byte[] sealed = cipher.doFinal(plain);
    Arrays.fill(plain, (byte) 0);
    byte[] iv = cipher.getIV();
    if (iv == null || iv.length != 12) {
      throw new GeneralSecurityException("the Keystore gave a nonce that is not 12 bytes");
    }
    byte[] entry = new byte[iv.length + sealed.length];
    System.arraycopy(iv, 0, entry, 0, iv.length);
    System.arraycopy(sealed, 0, entry, iv.length, sealed.length);
    commit(request, prefs.edit().putString(name, Base64.encodeToString(entry, Base64.NO_WRAP)));
  }

  /** Removes the entries named by the fields. */
  private static void delete(int request, SharedPreferences prefs, List<String> names) {
    SharedPreferences.Editor editor = prefs.edit();
    for (String name : names) {
      editor.remove(name);
    }
    commit(request, editor);
  }

  /** The key of the store, or null when the Keystore has none. */
  private static SecretKey existingKey() throws GeneralSecurityException {
    KeyStore ks = KeyStore.getInstance(KEYSTORE);
    try {
      ks.load(null);
    } catch (java.io.IOException e) {
      throw new GeneralSecurityException("the Android Keystore cannot be loaded", e);
    }
    KeyStore.Entry entry = ks.getEntry(KEY_ALIAS, null);
    if (entry instanceof KeyStore.SecretKeyEntry) {
      return ((KeyStore.SecretKeyEntry) entry).getSecretKey();
    }
    return null;
  }

  /** The key of the store, made the first time. */
  private static SecretKey key() throws GeneralSecurityException {
    SecretKey key = existingKey();
    if (key != null) {
      return key;
    }
    KeyGenerator gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE);
    gen.init(
        new KeyGenParameterSpec.Builder(
                KEY_ALIAS, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .build());
    return gen.generateKey();
  }

  private static void commit(int request, SharedPreferences.Editor editor) {
    if (editor.commit()) {
      answer(request, ANSWER_OK, new byte[0]);
    } else {
      answer(request, ANSWER_FAILED, "SharedPreferences could not write its file".getBytes(StandardCharsets.UTF_8));
    }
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
