// SPDX-License-Identifier: GPL-3.0-or-later

// Holds an Adreno's clock up while the guest's picture moves. The GPU is clocked by its load,
// and one that drew nothing stands at its slowest (160 to 222 MHz on an Adreno 840): it takes a
// quarter of a second of frames to raise it, and those are the first of every gesture and every
// animation. Measured there: 73, 46, 30, 23, 17, 14 and 10 ms for frames of 4 ms. (Android's
// performance hints change nothing of it on that phone.)
//
// What an app may ask for is OpenCL's: a context made with Qualcomm's cl_qcom_perf_hint, as high,
// has the driver run its work at the highest clock, which the GPU keeps for some 100 ms after.
// So a kernel of sixteen additions runs every 40 ms from a touch, or from where frames begin to
// follow one another, until neither has been for a while. Without the library or the extension
// (another make of GPU) nothing happens.
#pragma once
#include <dlfcn.h>
#include <pthread.h>

#include <chrono>
#include <condition_variable>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <mutex>
#include <thread>

class GpuClock {
 public:
  void start() {
    std::thread([this] { loop(); }).detach();
  }

  // A finger came down or moved.
  void touched() { hold(std::chrono::milliseconds(400)); }

  // A frame was given to the display: one by itself (a clock's hand, ten a second) is not worth
  // the clock, some that follow one another are.
  void presented() {
    std::unique_lock<std::mutex> l(lock_);
    const auto now = std::chrono::steady_clock::now();
    const bool follows = now - presented_ < std::chrono::milliseconds(60);
    presented_ = now;
    l.unlock();
    if (follows) hold(std::chrono::milliseconds(120));
  }

  // 1 where the clock can be held, 0 where not (yet).
  int state() {
    std::lock_guard<std::mutex> l(lock_);
    return ready_;
  }

 private:
  using Ptr = void*;
  using Clock = std::chrono::steady_clock;

  void hold(std::chrono::milliseconds how_long) {
    std::lock_guard<std::mutex> l(lock_);
    const auto until = Clock::now() + how_long;
    if (until <= until_) return;
    const bool asleep = until_ < Clock::now();
    until_ = until;
    if (asleep) wake_.notify_one();
  }

  template <typename F>
  static bool find(void* lib, const char* name, F* f) {
    return (*f = reinterpret_cast<F>(dlsym(lib, name))) != nullptr;
  }

  // The kernel, on a queue of a context whose work runs at the highest clock.
  bool prepare() {
    void* lib = dlopen("libOpenCL.so", RTLD_NOW);
    if (!lib) {
      // A program of an app's does not see the vendor's libraries by name. It may load them as
      // the system's Vulkan loads its driver: in the linker's namespace for those.
      if (void* support = dlopen("libvndksupport.so", RTLD_NOW))
        if (auto load = reinterpret_cast<void* (*)(const char*, int)>(dlsym(support, "android_load_sphal_library")))
          lib = load("/vendor/lib64/libOpenCL.so", RTLD_NOW);
    }
    if (!lib) return false;
    int (*platforms)(unsigned, Ptr*, unsigned*);
    int (*devices)(Ptr, uint64_t, unsigned, Ptr*, unsigned*);
    int (*device_info)(Ptr, unsigned, size_t, void*, size_t*);
    Ptr (*context)(const intptr_t*, unsigned, const Ptr*, Ptr, Ptr, int*);
    Ptr (*queue)(Ptr, Ptr, uint64_t, int*);
    Ptr (*program)(Ptr, unsigned, const char**, const size_t*, int*);
    int (*build)(Ptr, unsigned, const Ptr*, const char*, Ptr, Ptr);
    Ptr (*kernel)(Ptr, const char*, int*);
    Ptr (*buffer)(Ptr, uint64_t, size_t, Ptr, int*);
    int (*arg)(Ptr, unsigned, size_t, const void*);
    if (!find(lib, "clGetPlatformIDs", &platforms) || !find(lib, "clGetDeviceIDs", &devices) ||
        !find(lib, "clGetDeviceInfo", &device_info) || !find(lib, "clCreateContext", &context) ||
        !find(lib, "clCreateCommandQueue", &queue) || !find(lib, "clCreateProgramWithSource", &program) ||
        !find(lib, "clBuildProgram", &build) || !find(lib, "clCreateKernel", &kernel) ||
        !find(lib, "clCreateBuffer", &buffer) || !find(lib, "clSetKernelArg", &arg) ||
        !find(lib, "clEnqueueNDRangeKernel", &run_) || !find(lib, "clFinish", &finish_))
      return false;
    constexpr uint64_t kGpu = 1 << 2, kReadWrite = 1 << 0;
    constexpr unsigned kExtensions = 0x1030;
    constexpr intptr_t kPerfHint = 0x40C2, kHigh = 0x40C3;  // CL_CONTEXT_PERF_HINT_QCOM, CL_PERF_HINT_HIGH_QCOM
    Ptr p = nullptr, d = nullptr;
    if (platforms(1, &p, nullptr) || devices(p, kGpu, 1, &d, nullptr)) return false;
    static char extensions[16384];
    if (device_info(d, kExtensions, sizeof extensions - 1, extensions, nullptr) ||
        !strstr(extensions, "cl_qcom_perf_hint"))
      return false;
    const intptr_t high[] = {kPerfHint, kHigh, 0};
    const char* source = "kernel void up(global int* a) { a[get_global_id(0)] += 1; }";
    int e = 0;
    Ptr c = context(high, 1, &d, nullptr, nullptr, &e);
    if (!c || e) return false;
    queue_ = queue(c, d, 0, &e);
    if (!queue_ || e) return false;
    Ptr code = program(c, 1, &source, nullptr, &e);
    if (!code || e || build(code, 1, &d, "", nullptr, nullptr)) return false;
    kernel_ = kernel(code, "up", &e);
    if (!kernel_ || e) return false;
    Ptr b = buffer(c, kReadWrite, 4096, nullptr, &e);
    return b && !e && !arg(kernel_, 0, sizeof b, &b);
  }

  void loop() {
    pthread_setname_np(pthread_self(), "gpu-clock");
    if (!prepare()) {
      if (const char* why = dlerror()) fprintf(stderr, "gpu-host: the GPU's clock is its own: %s\n", why);
      return;
    }
    fprintf(stderr, "gpu-host: the GPU's clock is held up while the picture moves\n");
    std::unique_lock<std::mutex> l(lock_);
    ready_ = 1;
    for (;;) {
      wake_.wait(l, [this] { return Clock::now() < until_; });
      l.unlock();
      const size_t n = 16;
      const bool ok = !run_(queue_, kernel_, 1, nullptr, &n, nullptr, 0, nullptr, nullptr) && !finish_(queue_);
      l.lock();
      if (!ok) {
        ready_ = 0;
        return;
      }
      l.unlock();
      std::this_thread::sleep_for(std::chrono::milliseconds(40));
      l.lock();
    }
  }

  std::mutex lock_;
  std::condition_variable wake_;
  Clock::time_point until_{}, presented_{};
  int ready_ = 0;
  Ptr queue_ = nullptr, kernel_ = nullptr;
  int (*run_)(Ptr, Ptr, unsigned, const size_t*, const size_t*, const size_t*, unsigned, const Ptr*, Ptr*) = nullptr;
  int (*finish_)(Ptr) = nullptr;
};
