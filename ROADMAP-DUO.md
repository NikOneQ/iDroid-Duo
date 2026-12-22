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

1. ✅ Merge upstream `main` (114 commits, = release v0.6) into `duo` — 3befac1. Directly about smoothness:
   - #352 pace the guest at the rate the display allows
   - #513 / #827 / #817 ADPF hint sessions, P-core placement for display/render threads, boost of the first frame after idle
   - #663 coherent in-place color reads via `VK_EXT_shader_tile_image`; #890 two-subpass own-inputs on Qualcomm
   - #292 Android buffers returned with release fences; #298 shared framebuffer power state; #600 / #617 deferred and fair pipeline compiles; #510 refused pipelines cached
   - #894 IOSurface row alignment; #745 guest-memory copies only of what is used
   Then reconcile with our `gpu_clock.hpp` (1300 MHz hold) — keep whichever measures better, or both.
2. ✅ Rebuilt (`work/mk.sh all`, `work/host.sh` against reims-vgpu with v0.6's patch series in
   work/src/reims-vgpu-0.6, `work/apk.sh` over v0.6's release APK in work/apkx; old one in work/apkx-0.5),
   installed, root updated by work/upd.sh (registry 6-duo10), boots to Home on the cover screen.
3. Baseline table, measured on the glass, every row both screens.

   **Done 2026-12-12** (merge 3befac1 = v0.6 + Duo, installed as iDroid-Duo-0.7-wip, boots to Home).
   Cover screen, warm (a few minutes after boot); the layer gets 120 Hz (`frameRateOverride uid=10375 120`).
   Inner screen not yet measured (the phone was folded).

   | Scenario (cover screen) | fps | on time (8.3 ms) | worst frame |
   |---|---|---|---|
   | Home paging flick (3 runs) | 96–101 | 84–88 % | 50–83 ms, once per gesture |
   | Home paging slow drag | 108 | 94 % | 75 ms |
   | Control Center open / tap closed (2 runs) | 83–92 | 74–79 % | 58–83 ms |
   | Notification Center pull | 60 | 53 % | 75 ms (one run, recheck) |
   | right after boot (cold): paging flick | 74–92 | 75–83 % | 75 ms, several |

   Findings:
   - The GPU clock hold works: 1300 MHz from the first sample after the touch (kgsl gpuclk).
   - gpu-host's frame hint: swap → picture **10.2 ms at the median** (longest 56.6) against 8.3 ms:
     the host's part of a frame alone is longer than a refresh. Main thing to cut.
   - The prime cluster (cpu6-7, 4.74 GHz) idles at 883 MHz during gestures, the mid cluster runs
     1.0–1.8 of 3.6 GHz. Raising scaling_min_freq (root, test only) gave 106 fps / 88 % cold;
     uclamp.min 400 on all guest threads (root, test only) changed nothing warm. So: CPU clock is
     not the main limit once warm; the app cannot set uclamp itself (EPERM as its uid).
   - One long frame (5–10 refreshes) at the start of most gestures: the first frame after idle
     (touch → guest wakes → compositor → host). Second thing to cut.

   Inner screen (unfolded, same build): paging flick 74–85 fps / 75–84 %, slow drag 83 / 74 %,
   Control Center 80–85 / 74–76 % — lower than the cover screen (bigger picture, turned layer).

   Profile of an inner-screen flick (atrace sched + simpleperf, 2026-12-12):
   - Runqueue waits are tiny (median 0.01 ms, max 1.7 ms): scheduling is not the problem.
   - SpringBoard's main thread: median 4.5 ms of CPU per 8.3 ms frame, p90 the whole 8.3 ms;
     every long frame has it at 9–43 ms. Time is in iOS's own code (objc_msgSend, CoreFoundation,
     QuartzCore, UIKit, SpringBoardHome); ikernel's emulation is ~4 %.
   - backboardd's render thread: ~4 ms a frame, **28 % of it in `_platform_memcmp`'s 16-byte
     loop (0x18c1d53f0)** — almost surely the guest bundle's RgfxMemoryShadow comparing texture
     memory every frame. Biggest single target; scales with the picture (inner screen worse).
   - One reims-vgpu thread of gpu-host (25751) spikes to 12–63 ms inside long frames
     (host code, not yet symbolized): pipeline compiles or uploads, to be checked.
   - Even idle, each 8 Hz clock tick costs backboardd ~8 ms of CPU.
   - **GPU memory churn (main cause of the 12–63 ms frames):** gpu-host's GPU memory goes
     726 → 1173 MiB at every flick and back after it; ~200 direct-reclaim stalls (allocstall) and
     ~60 MB stolen synchronously per flick, kgsl_zero_page and lru_gen_look_around in the render
     thread. metal2vulkan's pool frees an allocation idle for 250 ms (memory.rs IDLE_AGE_NANOS);
     the inner screen's full-screen textures (23 MiB) exceed the 16 MiB unit and take allocations
     of their own, made again at each gesture. Patch 0038 (f211f94): idle age 3 s. Needs
     libreims_vgpu.so rebuilt by the fork's CI (apk.yml, workflow_dispatch on duo) — no Rust here.
   - **Patch 0038 measured** (CI build 49018194429, installed as 0.7.1-wip): memory now stays
     through a gesture session (654 → 1065 MiB held ~3 s, no re-allocation on the second flick), but
     the long frames stayed: the stalls were not mainly the pool's.
   - **The real allocator: vkCreateFramebuffer.** ftrace kgsl_mem_alloc + direct reclaim: the render
     thread (reims-vgpu.graphics) made ~880 GPU allocations a flick, 805 of exactly 64 KiB
     (order 4), all from Qualcomm's vkCreateFramebuffer (simpleperf dwarf stacks: 93 %), and took
     all the direct reclaim (158 ms in two flicks). metal2vulkan makes a framebuffer per pass on a
     device without VK_EXT_attachment_feedback_loop_layout and frees it at retirement. buddyinfo:
     almost no free blocks of order ≥ 3; Samsung sets vm.compaction_proactiveness 0 (setting 20
     made it worse: 62–81 fps). Pinning SpringBoard/backboardd to the prime cores changed nothing.
     **Patch 0039** (fd363c6): a 64-entry framebuffer cache keyed by render pass + views + size,
     only for passes of listed attachment views, forgotten when the reaper frees those views.
   - **Patch 0039 measured** (CI 49022872546): 64 KiB allocations per two flicks 880 → 8; host
     swap → picture during motion 5.7–6.7 ms at the median (was 10.2). Warm flicks 92–94 fps,
     84–86 % on time; Settings scroll 93 fps / 81 %. What is left in motion: SpringBoard's main
     thread (spikes of 20–43 ms), backboardd's render thread (memcmp), WidgetRenderer, kswapd and
     kcompactd; and the first flick after a pause made 8 x 45 MiB RGBA16F textures again (patch
     0040: idle age 20 s).
   - Boot to Home measured at ~16 s from the app's start (the earlier 85–95 s was the first boot
     after a root update).
   - The memcmp in backboardd is RgfxMemoryShadow (guest bundle): no-copy buffers over app memory
     are shadowed because iDroid's kext emulation offers no kRgfxKextFeaturePagesBlock (the host
     offers RGFX_FEATURE_PAGES_BUFFERS). Real fix: let gpu-host map the guest process's pages
     (guest memory backed by shared memory) and answer pages blocks — a large change.

## Phase 1 — 120 Hz, as smooth as a real iPhone (main goal)

Target: **≥ 97 % of frames on time at 8.3 ms in every row above, no frame over 16.7 ms**, held for 10 minutes without thermal throttling.

1. **Display path**
   - Panel surface: `setFrameRate(120, FIXED_SOURCE, ALWAYS)` + `setFrameRateCategory(HIGH)` while iOS draws, idle → let it drop (battery). Verify `dumpsys SurfaceFlinger` shows 120 for our layer, never a 60 override.
   - iOS side reports 120 Hz ProMotion: `UIScreen.maximumFramesPerSecond == 120`, CADisplayLink at 120, CA's preferred-rate ranges honoured (device tree `display-max-refresh`/ProMotion keys for iPhone19,4).
   - Vsync alignment: the guest's frame clock locked to Android's Choreographer vsync (no beat between two clocks = the cause of the "1 of 4 frames late" pattern).
   - Buffer count/latency: double vs triple buffering measured (latency to the finger vs drops).
0. **Next, in this order:** (a) the memcmp in backboardd: find its caller (simpleperf --call-graph fp)
   and replace whole-memory compares with dirty tracking (the guest bundle needs the CI/Mac build —
   or a host-side answer); (b) gpu-host's 12–63 ms spikes on thread reims-vgpu.graphics;
   (c) SpringBoard's main-thread cost per frame (prime cores for it while touching?); then the items below.
2. **GPU**
   - Measure our clock hold vs upstream ADPF; heat and battery over 10 min; drop the hold when idle.
   - Per-frame `RgfxMemoryShadow` memcmp of all texture memory → dirty tracking (write-protect + fault, or guest-side dirty ranges). Largest steady CPU cost per frame.
   - Persistent Vulkan pipeline cache across boots + warm-up of the SpringBoard/CC/keyboard pipelines at boot → no first-use stutter.
   - Turnip vs Qualcomm driver compared on the Adreno 840 (now selectable in Settings, #832).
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
   - ✅ 2026-12-21 (98b7dec9): the unfolded phone held upright shows the Duo's OUTER panel (iOS hears the hinge shut, on the hinge spring); landscape = inner panel. Portrait worked like this before 2cdac05f, which made the hinge pick the panel.
   - Next: the real Duo way. backboardd and SpringBoard cannot open the "Device Orientation" and "Hinge" HID services (plugin type 3BC5CC87-845E-48AB-A9C2-9436001BA68A = AppleSPU.kext/PlugIns/AppleSPULib.plugin, factory 44F6B535-…). Give those services IOCFPlugInTypes in tools/fwprep/registry.go (motionServices, hinge) and answer AppleSPULib's user client in kernel/iokit.cpp: Start = IOServiceOpen(type 0x61736864 'ashd'), Open = IOConnectCallMethod selector 3 then IOConnectMapMemory type 0 (data queue), Close = selector 4; SendCommand 0x245b718b4, CopyEventMultiple 0x245b74dd8 still to read. Then SpringBoard gets a hinge angle and a device orientation of its own.
3. Fold / unfold: switch inner ↔ cover screen live without restarting iOS, real hinge angle to the Duo's hinge sensor.
4. Android back gesture off over the panel (iOS has its own edge swipe back).
5. Keyboard: hardware keyboard / Gboard passthrough option next to the iOS keyboard.

## Phase 3 — daily use

0. ✅ **Done 2026-12-13 (b5cddc2, RunningService, specialUse foreground service):** iOS stays
   alive through Home, Recents and four heavy apps opened after it (oom adj 50), and comes back in
   60 ms. Was: **iOS must survive leaving the app** (found 2026-12-12): switching to another app / Recents,
   One UI's memory sweep killed dev.idroid.panel 5 s later ("has died: svcb+50"), and iOS with it.
   A foreground service with a notification while iOS runs (perceptible adj), exempt from battery
   optimisation, and fewer resident megabytes while in the background.
1. Boot 85–95 s → < 30 s; cold start once, then **stay resident** (foreground service, exempt from battery optimisation, survives One UI's app killer); resume < 1 s.
2. Network in all apps (upstream #210) — needed for Safari, App Store-free downloads, iMessage-less apps.
3. Audio in/out, volume keys, media controls; vibration → iOS haptics.
4. Notifications from iOS apps mirrored to Android (optional), clipboard shared both ways.
5. Files: a shared folder `/sdcard/Download/iDroid` ↔ iOS Files "On My iPhone/Android".
6. Battery and charge state, brightness tied to Android's.
7. Reminders' time alarms do not fire (a reminder set to 21:13 on 2026-12-21 gave no banner); Shortcuts' «Show Notification» works. Look at remindd / its alarm engine (dasd, timed).
8. Bugs carried over: Wallet blank, HEIC with alpha smeared, wallpaper gallery (+) spinning, 1 of ~15 boots stuck on the logo, live (Mercury) wallpaper later.
9. Backup/restore of the iOS user data (apps, settings) to /sdcard.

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
