package org.lifevault.app.core.network

enum class FailureKind { NETWORK, AUTHENTICATION, SERVER, INVALID_RESPONSE, SESSION_CHANGED }

class ApiFailure(
    val code: Int? = null,
    val httpStatus: Int? = null,
    val kind: FailureKind,
    override val message: String,
    cause: Throwable? = null,
) : Exception(message, cause)
