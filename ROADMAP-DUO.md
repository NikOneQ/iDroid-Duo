# iDroid Duo — roadmap to a daily second system

Goal: iOS (iPhone Duo firmware, iPhone19,4, 27.2.1) on the Fold8 as a second system you can live in:
**every frame at 120 Hz first**, then daily-use comfort, then installing apps (IPA) from inside iOS.

State at the start (2026-12-12, branch `duo` = upstream 5d6d429 + 6 local commits, 0.6-wip installed):
scrolling ~100 fps, paging / Control Center ~70 fps (≈75 % of frames on time), boot 85–95 s,
upstream `main` is 114 commits ahead (ADPF, pacing, tile-image reads, IPA installer UI…).

Rule for every step: measured on the glass (`work/glass.py`, frames at 8.3 ms), held finger / slow drag
back / flick, inner screen portrait + landscape and the cover screen; APK + sources to
/sdcard/Download/mymodules; local commit; push to NikOneQ/iDroid only after asking.

---

## Phase 0 — catch up and set the baseline (first)

1. Merge upstream `main` (114 commits) into `duo`. Directly about smoothness:
   - #352 pace the guest at the rate the display allows
   - #513 / #827 / #817 ADPF hint sessions, P-core placement for display/render threads, boost of the first frame after idle
   - #663 coherent in-place color reads via `VK_EXT_shader_tile_image`; #890 two-subpass own-inputs on Qualcomm
   - #292 Android buffers returned with release fences; #298 shared framebuffer power state; #600 / #617 deferred and fair pipeline compiles; #510 refused pipelines cached
   - #894 IOSurface row alignment; #745 guest-memory copies only of what is used
   Then reconcile with our `gpu_clock.hpp` (1300 MHz hold) — keep whichever measures better, or both.
2. Rebuild (`work/mk.sh all`, `work/host.sh`, `work/apk.sh`), install, re-check the Duo-specific patches
   (panel rotation 0x1844718E0, sRGB 0x18441F954) still apply.
3. Baseline table, measured on the glass, every row both screens:

   | Scenario | fps | on time (8.3 ms) | worst frame |
   |---|---|---|---|
   | Home paging flick | | | |
   | Home paging held finger + slow back | | | |
   | Control Center pull / release | | | |
   | Notification Center pull | | | |
   | App open from icon / close by Home swipe | | | |
   | App switcher | | | |
   | Settings scroll (long list) | | | |
   | Safari scroll (heavy page) | | | |
   | Keyboard appear / typing | | | |
   | Spotlight pull-down | | | |

## Phase 1 — 120 Hz, as smooth as a real iPhone (main goal)

Target: **≥ 97 % of frames on time at 8.3 ms in every row above, no frame over 16.7 ms**, held for 10 minutes without thermal throttling.

1. **Display path**
   - Panel surface: `setFrameRate(120, FIXED_SOURCE, ALWAYS)` + `setFrameRateCategory(HIGH)` while iOS draws, idle → let it drop (battery). Verify `dumpsys SurfaceFlinger` shows 120 for our layer, never a 60 override.
   - iOS side reports 120 Hz ProMotion: `UIScreen.maximumFramesPerSecond == 120`, CADisplayLink at 120, CA's preferred-rate ranges honoured (device tree `display-max-refresh`/ProMotion keys for iPhone19,4).
   - Vsync alignment: the guest's frame clock locked to Android's Choreographer vsync (no beat between two clocks = the cause of the "1 of 4 frames late" pattern).
   - Buffer count/latency: double vs triple buffering measured (latency to the finger vs drops).
2. **GPU**
   - Measure our clock hold vs upstream ADPF; heat and battery over 10 min; drop the hold when idle.
   - Per-frame `RgfxMemoryShadow` memcmp of all texture memory → dirty tracking (write-protect + fault, or guest-side dirty ranges). Largest steady CPU cost per frame.
   - Persistent Vulkan pipeline cache across boots + warm-up of the SpringBoard/CC/keyboard pipelines at boot → no first-use stutter.
   - Turnip vs Qualcomm driver compared on the Adreno 830 (now selectable in Settings, #832).
3. **CPU / scheduling**
   - backboardd, render server, SpringBoard main thread on P-cores with uclamp boost while touching (#513 base).
   - Profile one paging flick with perfetto + guest os_log: where the late frames' time goes (guest CPU / gpu-host / compositor).
   - Translation/emulation hot paths of the kernel layer seen in the profile (mach_msg, kevent, IOSurface locking).
4. **Input → frame latency**
   - Touch events delivered on the same vsync they arrive; resampled/predicted touches like iOS (no 1-frame lag behind the finger).
   - Touch to first frame < 2 refreshes (measured with a high-speed recording or input timestamp vs present time).
5. Measurement automation: `work/glass.py` scenarios in one script → table above in one run, to catch regressions after each build.

## Phase 2 — gestures, screens and the Fold

1. Bottom-edge Home / app-switcher swipe goes to iOS 1:1 with the finger (today One UI holds the strip and `PanelView.finishHome` replays it). Option: `navigation_bar_gesture_while_hidden=0` — **user's decision**; or gesture-exclusion rects on the panel.
2. Rotation: iOS turns with the phone (`MotionSensors.IOS_TURNS`), landscape apps on the inner screen.
3. Fold / unfold: switch inner ↔ cover screen live without restarting iOS, real hinge angle to the Duo's hinge sensor.
4. Android back gesture off over the panel (iOS has its own edge swipe back).
5. Keyboard: hardware keyboard / Gboard passthrough option next to the iOS keyboard.

## Phase 3 — daily use

1. Boot 85–95 s → < 30 s; cold start once, then **stay resident** (foreground service, exempt from battery optimisation, survives One UI's app killer); resume < 1 s.
2. Network in all apps (upstream #210) — needed for Safari, App Store-free downloads, iMessage-less apps.
3. Audio in/out, volume keys, media controls; vibration → iOS haptics.
4. Notifications from iOS apps mirrored to Android (optional), clipboard shared both ways.
5. Files: a shared folder `/sdcard/Download/iDroid` ↔ iOS Files "On My iPhone/Android".
6. Battery and charge state, brightness tied to Android's.
7. Bugs carried over: Wallet blank, HEIC with alpha smeared, wallpaper gallery (+) spinning, 1 of ~15 boots stuck on the logo, live (Mercury) wallpaper later.
8. Backup/restore of the iOS user data (apps, settings) to /sdcard.

## Phase 4 — installing apps (IPA), from inside iOS too

Already upstream: share an `.ipa` to iDroid / "Install in iOS", install from launcher settings with progress (#558, #761), ad-hoc signing of unsigned Mach-O (#543), roll back a failed update (#759), `scripts/install-ipa.sh` (#826).
**Limit that stays:** App Store downloads are FairPlay-encrypted and cannot run; only decrypted / open-source / developer IPAs.

1. **Download inside iOS → installed:** `idroid-installd` watches the Files app's Downloads (Safari saves there) and the shared Android folder for new `*.ipa`, installs, shows an iOS notification "Installed X".
2. **"Open in → Install"** from Files / Safari: a small action/share extension that hands the file to installd.
3. **App library in iOS:** a tiny app that reads AltStore-style source JSON (user-added URLs), lists apps, downloads and installs/updates them in one tap.
4. Uninstall / list installed IPAs from Android settings; update in place keeping data.
5. Entitlements / app groups for sideloaded apps that need them (keychain groups, extensions).

## Phase 5 — release

- Version bumps per milestone (0.7 = upstream merged + baseline, 0.8 = 120 Hz target met, …).
- Push to NikOneQ/iDroid and CI builds — after the user agrees; signing with our own key (`idroid-duo.jks`), never the debug key.
- Each APK + sources tarball saved to /sdcard/Download/mymodules.

## Open questions for the user

- One UI full-screen gesture setting (`navigation_bar_gesture_while_hidden`) — may we change it?
- Push `duo` to the fork?
