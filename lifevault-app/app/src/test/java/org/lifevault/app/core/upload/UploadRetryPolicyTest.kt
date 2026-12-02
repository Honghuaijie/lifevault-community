package org.lifevault.app.core.upload

import org.junit.Assert.*
import org.junit.Test

class UploadRetryPolicyTest {
    @Test fun backoffIsBoundedAndJitterNeverMakesRetryEarlier() {
        listOf(5000L, 15000L, 45000L, 120000L, 300000L, 300000L).forEachIndexed { index, base ->
            assertEquals(base, UploadRetryPolicy.delayMillis(index, 0.0))
            assertEquals((base * 1.2).toLong(), UploadRetryPolicy.delayMillis(index, 1.0))
        }
    }
}
