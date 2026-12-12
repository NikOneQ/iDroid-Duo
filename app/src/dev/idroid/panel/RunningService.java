// SPDX-License-Identifier: GPL-3.0-or-later
package dev.idroid.panel;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.graphics.drawable.Icon;
import android.os.Build;
import android.os.IBinder;

/**
 * Keeps the app, and with it the guest, alive while iOS runs and the panel is not on the
 * screen. Without it, the moment the user switches to another app or opens Recents the
 * process is only cached, and One UI's memory sweep ends it within seconds (seen on a Galaxy
 * Z Fold8: "has died: svcb+50" five seconds after the switch), the whole system with it. A
 * foreground service holds the process at a perceptible level; its notification says iOS runs
 * and offers to open it or to power it off.
 *
 * Started once a boot is running (MainActivity), ended by Kernel.shutdown or its Stop action.
 */
public final class RunningService extends Service {
    private static final String CHANNEL = "running";
    private static final int NOTIFICATION = 7;
    private static final String STOP = "dev.idroid.panel.STOP_IOS";
    private static volatile RunningService running;

    /** iOS runs: hold the process in the foreground from now on. */
    static void start(Context c) {
        if (running != null) return;
        try {
            c.startForegroundService(new Intent(c, RunningService.class));
        } catch (RuntimeException e) {  // not allowed from the background, or no such service
            android.util.Log.w("iDroid", "No foreground service for the running system", e);
        }
    }

    /** iOS stopped: the process may go as any other. */
    static void end() {
        RunningService s = running;
        if (s != null) s.stopSelf();
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        if (intent != null && STOP.equals(intent.getAction())) {
            new Thread(Kernel::shutdown, "stop").start();
            stopSelf();
            return START_NOT_STICKY;
        }
        running = this;
        if (Build.VERSION.SDK_INT >= 34)
            startForeground(NOTIFICATION, notification(), ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
        else
            startForeground(NOTIFICATION, notification());
        return START_NOT_STICKY;  // after a kill, the next open of the app boots again
    }

    @Override
    public void onDestroy() {
        running = null;
        super.onDestroy();
    }

    private Notification notification() {
        NotificationManager nm = getSystemService(NotificationManager.class);
        nm.createNotificationChannel(new NotificationChannel(CHANNEL, getString(R.string.running_channel),
                NotificationManager.IMPORTANCE_MIN));
        String system = Device.current(this).system;
        PendingIntent open = PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class)
                        .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_REORDER_TO_FRONT),
                PendingIntent.FLAG_IMMUTABLE);
        PendingIntent stop = PendingIntent.getService(this, 1,
                new Intent(this, RunningService.class).setAction(STOP), PendingIntent.FLAG_IMMUTABLE);
        return new Notification.Builder(this, CHANNEL)
                .setSmallIcon(R.drawable.ic_launcher_monochrome)
                .setContentTitle(getString(R.string.running_title, system))
                .setContentText(getString(R.string.running_text))
                .setOngoing(true)
                .setOnlyAlertOnce(true)
                .setShowWhen(false)
                .setContentIntent(open)
                .addAction(new Notification.Action.Builder(
                        Icon.createWithResource(this, R.drawable.ic_launcher_monochrome),
                        getString(R.string.running_stop, system), stop).build())
                .build();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
