// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import android.content.Context;
import android.hardware.Sensor;
import android.hardware.SensorEvent;
import android.hardware.SensorEventListener;
import android.hardware.SensorManager;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;

/**
 * This phone's hinge, as the iPhone's: the angle of Android's sensor goes to iOS, whose picture
 * follows it from one panel to the other as the phone opens and closes. The sensor speaks when
 * the angle changes, on some phones only every so many degrees: the angle sent moves to the one
 * last heard with a critical spring, so that it is the hand's where the sensor is quick and
 * smooth where it is not. iOS is told when the hinge has come to rest.
 */
final class HingeLink implements SensorEventListener {
    private static final long STEP_MS = 8;
    /** The spring's response, seconds: what the picture is behind the hand at the most. */
    private static final float RESPONSE = 0.12f;
    private static final float REST_DEGREES = 0.3f, REST_SPEED = 3f;

    private static volatile float heard = -1;  // the last angle of the sensor, or -1

    private final SensorManager sensors;
    private final Sensor sensor;
    private final Handler main = new Handler(Looper.getMainLooper());
    private PanelLink link;
    private float angle = -1, speed;  // what iOS was last told
    private boolean moving;
    private long at;
    private final Runnable step = this::step;

    HingeLink(Context c) {
        sensors = c.getSystemService(SensorManager.class);
        sensor = android.os.Build.VERSION.SDK_INT >= 30 ? sensors.getDefaultSensor(Sensor.TYPE_HINGE_ANGLE) : null;
    }

    /** The hinge as iOS starts: the sensor's word, or by the size of the screen the app is on. */
    static float last(Context c) {
        if (heard >= 0) return heard;
        return c.getResources().getConfiguration().smallestScreenWidthDp >= 600 ? 180 : 0;
    }

    void start(PanelLink to) {
        link = to;
        angle = -1;
        if (sensor != null) sensors.registerListener(this, sensor, SensorManager.SENSOR_DELAY_FASTEST, main);
    }

    void stop() {
        sensors.unregisterListener(this);
        main.removeCallbacks(step);
        moving = false;
        link = null;
    }

    /** iOS is there (again): it is told where the hinge is. */
    void tell() {
        main.post(() -> {
            if (link != null && heard >= 0 && !moving) link.hinge(angle = heard, 0);
        });
    }

    @Override
    public void onSensorChanged(SensorEvent e) {
        heard = Math.max(0, Math.min(180, e.values[0]));
        if (angle < 0) {  // the first word: where it is, not a move
            angle = heard;
            if (link != null) link.hinge(angle, 0);
            return;
        }
        if (moving || Math.abs(heard - angle) < REST_DEGREES) return;
        moving = true;
        at = SystemClock.uptimeMillis();
        main.postDelayed(step, STEP_MS);
    }

    private void step() {
        if (link == null) return;
        long now = SystemClock.uptimeMillis();
        float dt = Math.min(0.05f, (now - at) / 1000f), w = (float) (2 * Math.PI) / RESPONSE;
        at = now;
        // The critical spring's own solution over dt: steady however long a step takes.
        float x = angle - heard, b = speed + w * x, decay = (float) Math.exp(-w * dt);
        angle = Math.max(0, Math.min(180, heard + (x + b * dt) * decay));
        speed = (speed - w * b * dt) * decay;
        if (Math.abs(angle - heard) < REST_DEGREES && Math.abs(speed) < REST_SPEED) {
            angle = heard;
            speed = 0;
            moving = false;
            link.hinge(angle, 0);
            return;
        }
        link.hinge(angle, speed == 0 ? 0.01f : speed);
        main.postDelayed(step, STEP_MS);
    }

    @Override
    public void onAccuracyChanged(Sensor s, int accuracy) { }
}
