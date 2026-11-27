package dev.agentfold.app.data

import android.content.Context
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey
import org.json.JSONArray
import org.json.JSONObject

class HostStore(context: Context) {
    private val prefs = runCatching {
        val master = MasterKey.Builder(context).setKeyScheme(MasterKey.KeyScheme.AES256_GCM).build()
        EncryptedSharedPreferences.create(
            context,
            "agentfold_hosts",
            master,
            EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
            EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM,
        )
    }.getOrElse {
        context.getSharedPreferences("agentfold_hosts_fallback", Context.MODE_PRIVATE)
    }

    fun list(): List<HostProfile> {
        val raw = prefs.getString("hosts", null) ?: return listOf(defaultLocal())
        val arr = JSONArray(raw)
        if (arr.length() == 0) return listOf(defaultLocal())
        return buildList {
            for (i in 0 until arr.length()) {
                val o = arr.getJSONObject(i)
                add(
                    HostProfile(
                        id = o.getString("id"),
                        name = o.getString("name"),
                        kind = o.getString("kind"),
                        baseUrl = o.getString("baseUrl"),
                        token = o.optString("token"),
                        sshHost = o.optString("sshHost"),
                        sshUser = o.optString("sshUser"),
                    )
                )
            }
        }
    }

    fun save(hosts: List<HostProfile>) {
        val arr = JSONArray()
        hosts.forEach { h ->
            arr.put(
                JSONObject()
                    .put("id", h.id)
                    .put("name", h.name)
                    .put("kind", h.kind)
                    .put("baseUrl", h.baseUrl)
                    .put("token", h.token)
                    .put("sshHost", h.sshHost)
                    .put("sshUser", h.sshUser)
            )
        }
        prefs.edit().putString("hosts", arr.toString()).apply()
    }

    fun upsert(host: HostProfile) {
        val cur = list().toMutableList()
        val i = cur.indexOfFirst { it.id == host.id }
        if (i >= 0) cur[i] = host else cur.add(host)
        save(cur)
    }

    fun remove(id: String) {
        if (id == "local") return
        save(list().filterNot { it.id == id })
    }

    fun activeId(): String = prefs.getString("active", "local") ?: "local"
    fun setActive(id: String) = prefs.edit().putString("active", id).apply()

    fun active(): HostProfile = list().firstOrNull { it.id == activeId() } ?: defaultLocal()

    companion object {
        fun defaultLocal() = HostProfile(
            id = "local",
            name = "This phone",
            kind = "local",
            baseUrl = "http://127.0.0.1:8788",
            token = "",
        )
    }
}
