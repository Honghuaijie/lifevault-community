package org.lifevault.app.feature.settings

import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Test
class AccountRepositoryTest {
    @Test fun loadsAccountCreationTimeFromServer() = runBlocking {
        val repository=AccountRepository { method,path,body ->
            assertEquals("GET",method);assertEquals("v1/user/account/get",path);assertNull(body)
            """{"account":{"id":1,"username":"alice","createdAt":"2026-01-01T00:00:00Z"}}"""
        }
        assertEquals("2026-01-01T00:00:00Z",repository.get().createdAt)
    }
    @Test fun passwordValidationPreservesLiteralInputAndRequiresConfirmation() {
        assertNotNull(passwordError("","12345678","12345678"))
        assertNotNull(passwordError("old","1234567","1234567"))
        assertNotNull(passwordError("old","12345678","12345679"))
        assertNull(passwordError("old"," 123456 "," 123456 "))
    }
}
