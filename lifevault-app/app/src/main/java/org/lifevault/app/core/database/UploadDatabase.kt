package org.lifevault.app.core.database

import android.content.Context
import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase

@Database(entities = [UploadTaskEntity::class, UploadPartEntity::class, ExecutionLeaseEntity::class], version = 1, exportSchema = true)
abstract class UploadDatabase : RoomDatabase() {
    abstract fun uploads(): UploadDao
    companion object {
        fun open(context: Context): UploadDatabase = Room.databaseBuilder(
            context.applicationContext, UploadDatabase::class.java, "uploads.db",
        ).build()
    }
}
