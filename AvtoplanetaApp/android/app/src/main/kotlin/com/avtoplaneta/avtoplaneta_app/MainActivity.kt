package com.avtoplaneta.avtoplaneta_app

import android.os.Build
import android.webkit.CookieManager
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    companion object {
        private const val CHANNEL = "com.avtoplaneta.app/device"
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, CHANNEL).setMethodCallHandler { call, result ->
            when (call.method) {
                "getSupportedAbis" -> result.success(Build.SUPPORTED_ABIS.toList())
                "getWebViewCookies" -> {
                    val urls = call.argument<List<String>>("urls") ?: listOf(
                        "https://my.drom.ru",
                        "https://baza.drom.ru",
                        "https://drom.ru"
                    )
                    val cookieManager = CookieManager.getInstance()
                    cookieManager.flush()
                    val merged = LinkedHashMap<String, String>()
                    for (url in urls) {
                        val raw = cookieManager.getCookie(url) ?: continue
                        for (part in raw.split(";")) {
                            val trimmed = part.trim()
                            val idx = trimmed.indexOf('=')
                            if (idx > 0) {
                                val name = trimmed.substring(0, idx).trim()
                                val value = trimmed.substring(idx + 1).trim()
                                if (name.isNotEmpty() && value.isNotEmpty()) {
                                    merged[name] = value
                                }
                            }
                        }
                    }
                    val header = merged.entries.joinToString("; ") { "${it.key}=${it.value}" }
                    result.success(header)
                }
                "clearWebViewCookies" -> {
                    val cookieManager = CookieManager.getInstance()
                    cookieManager.removeAllCookies {
                        cookieManager.flush()
                        result.success(true)
                    }
                }
                else -> result.notImplemented()
            }
        }
    }
}
