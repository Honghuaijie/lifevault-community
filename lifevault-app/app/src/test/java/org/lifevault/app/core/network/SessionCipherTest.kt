package org.lifevault.app.core.network

import javax.crypto.KeyGenerator
import org.junit.Assert.*
import org.junit.Test

class SessionCipherTest {
    private val key = KeyGenerator.getInstance("AES").apply { init(256) }.generateKey()
    @Test fun ciphertextHidesCookiesAndRoundTrips() {
        val cipher = SessionCipher(key, "https://api.example.com")
        val secret = "lv_refresh=private-token".toByteArray()
        val encoded = cipher.encrypt(secret)
        assertFalse(String(encoded).contains("private-token"))
        assertArrayEquals(secret, cipher.decrypt(encoded))
    }
    @Test fun corruptedRecordIsRejected() {
        val cipher = SessionCipher(key, "origin")
        val encoded = cipher.encrypt("cookie".toByteArray())
        encoded[encoded.lastIndex] = (encoded.last().toInt() xor 1).toByte()
        assertTrue(runCatching { cipher.decrypt(encoded) }.isFailure)
    }
    @Test fun anotherServerCannotReadRecord() {
        val encoded = SessionCipher(key, "server-a").encrypt("cookie".toByteArray())
        assertTrue(runCatching { SessionCipher(key, "server-b").decrypt(encoded) }.isFailure)
    }
}
