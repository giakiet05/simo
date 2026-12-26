package com.simolab.simo.online

import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import java.util.TimeZone

/** Hosts the app and tells it the IANA name of the phone's time zone, which Dart cannot read. */
class MainActivity : FlutterActivity() {
    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "simo/device").setMethodCallHandler { call, result ->
            if (call.method == "timezone") result.success(TimeZone.getDefault().id) else result.notImplemented()
        }
    }
}
