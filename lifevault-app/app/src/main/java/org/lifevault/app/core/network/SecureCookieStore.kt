package org.lifevault.app.core.network

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.AtomicFile
import java.io.File
import java.security.GeneralSecurityException
import java.security.KeyStore
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import org.lifevault.app.core.model.Account
import org.json.JSONArray
import org.json.JSONException
import org.json.JSONObject

/** Must be constructed and accessed from an IO dispatcher, never a Composable. */
class SecureCookieStore(context: Context, private val origin: String) : SessionPersistence {
    private val file = AtomicFile(File(context.noBackupFilesDir, "session.enc"))
    private val alias = "lifevault.session.v1"
    private fun cipher(): SessionCipher {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        val key = (store.getKey(alias, null) as? SecretKey) ?: KeyGenerator
            .getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").apply {
                init(KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .setUserAuthenticationRequired(false)
                    .build())
            }.generateKey()
        return SessionCipher(key, origin)
    }

    @Synchronized override fun read(): StoredSession? {
        if (!file.baseFile.exists()) return null
        return try {
            val json = JSONObject(String(cipher().decrypt(file.readFully()), Charsets.UTF_8))
            val account = Account(json.getLong("id"), json.getString("username"))
            require(account.id > 0)
            val list = json.getJSONArray("cookies")
            StoredSession(account, (0 until list.length()).map { list.getString(it) })
        } catch (_: GeneralSecurityException) {
            file.delete()
            null
        } catch (_: JSONException) {
            file.delete()
            null
        } catch (_: IllegalArgumentException) {
            file.delete()
            null
        }
    }

    @Synchronized override fun write(value: StoredSession?) {
        if (value == null) { file.delete(); return }
        val json = JSONObject().put("id", value.account.id).put("username", value.account.username)
            .put("cookies", JSONArray(value.cookies)).toString()
        val bytes = cipher().encrypt(json.toByteArray(Charsets.UTF_8))
        val stream = file.startWrite()
        try {
            stream.write(bytes)
            file.finishWrite(stream)
        } catch (error: Exception) {
            file.failWrite(stream)
            throw error
        }
    }
}
