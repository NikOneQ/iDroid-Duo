// SPDX-License-Identifier: GPL-3.0-or-later

#include "isa_compat.h"

#include <asm/sigcontext.h>
#include <sys/auxv.h>
#include <sys/random.h>
#include <sys/uio.h>
#include <unistd.h>

#include <array>
#include <atomic>
#include <bit>
#include <cerrno>
#include <cstdint>
#include <cstring>

#include "log.h"
#include "vm.h"

namespace idroid::isa_compat {
namespace {

bool g_jscvt, g_address_pac, g_generic_pac, g_rcpc, g_x1;
std::array<uint64_t, 2> g_generic_key;

fpsimd_context* fp_context(mcontext_t& m) {
  auto* p = m.__reserved;
  auto* end = p + sizeof m.__reserved;
  while (static_cast<size_t>(end - p) >= sizeof(_aarch64_ctx)) {
    auto* header = reinterpret_cast<_aarch64_ctx*>(p);
    if (header->size < sizeof *header || (header->size & 15) || header->size > end - p)
      break;
    if (header->magic == FPSIMD_MAGIC && header->size == sizeof(fpsimd_context))
      return reinterpret_cast<fpsimd_context*>(p);
    p += header->size;
  }
  return nullptr;
}

// FJCVTZS truncates toward zero modulo 2^32. The Z flag records whether the
// signed conversion was exact, with negative zero treated as inexact.
bool jscvt(mcontext_t& m, uint32_t insn) {
  auto* fp = fp_context(m);
  if (!fp || (fp->fpcr & 3)) return false;  // Alternate FP modes (AH/FIZ).
  const uint64_t bits = fp->vregs[(insn >> 5) & 31];
  const unsigned exponent = (bits >> 52) & 0x7ff;
  const uint64_t fraction = bits & ((1ull << 52) - 1);
  const bool negative = bits >> 63;
  constexpr uint32_t kInvalid = 1u, kInexact = 1u << 4, kInputDenormal = 1u << 7;
  uint32_t result = 0, exception = 0;
  bool exact = bits == 0;

  if (exponent == 0x7ff) {
    exception = kInvalid;
  } else if (exponent < 1023) {
    if (exponent || fraction)
      exception = exponent == 0 && (fp->fpcr & (1u << 24)) ? kInputDenormal : kInexact;
  } else {
    const unsigned shift = exponent - 1023;
    const uint64_t significand = (1ull << 52) | fraction;
    uint64_t magnitude = 0;
    bool integral = true;
    if (shift < 52) {
      const unsigned right = 52 - shift;
      magnitude = significand >> right;
      integral = (significand & ((1ull << right) - 1)) == 0;
    } else if (shift < 84) {
      magnitude = significand << (shift - 52);
    }
    result = static_cast<uint32_t>(negative ? 0 - magnitude : magnitude);
    const bool in_range = shift <= 31 && magnitude <= (negative ? 0x80000000ull : 0x7fffffffull);
    exception = !in_range ? kInvalid : !integral ? kInexact : 0;
    exact = exception == 0;
  }
  if (fp->fpcr & (exception << 8)) return false;  // Trapping FP exceptions.
  fp->fpsr |= exception;
  if ((insn & 31) != 31) m.regs[insn & 31] = result;
  m.pstate = (m.pstate & ~0xf0000000ull) | (exact ? 1ull << 30 : 0);
  m.pc += 4;
  return true;
}

// Software PACGA yields a keyed 32-bit code in the upper half of the result.
// Keep the key across guest forks so related processes compute the same code.
uint64_t generic_code(uint64_t pointer, uint64_t modifier) {
  const auto [k0, k1] = g_generic_key;
  uint64_t v0 = 0x736f6d6570736575ull ^ k0;
  uint64_t v1 = 0x646f72616e646f6dull ^ k1;
  uint64_t v2 = 0x6c7967656e657261ull ^ k0;
  uint64_t v3 = 0x7465646279746573ull ^ k1;
  // SipHash-2-4 over the two 64-bit operands.
  const auto round = [&] {
    v0 += v1;
    v1 = std::rotl(v1, 13) ^ v0;
    v0 = std::rotl(v0, 32);
    v2 += v3;
    v3 = std::rotl(v3, 16) ^ v2;
    v0 += v3;
    v3 = std::rotl(v3, 21) ^ v0;
    v2 += v1;
    v1 = std::rotl(v1, 17) ^ v2;
    v2 = std::rotl(v2, 32);
  };
  for (const uint64_t word : {pointer, modifier, uint64_t{16} << 56}) {
    v3 ^= word;
    round();
    round();
    v0 ^= word;
  }
  v2 ^= 0xff;
  for (unsigned i = 0; i < 4; ++i) round();
  return (v0 ^ v1 ^ v2 ^ v3) & 0xffffffff00000000ull;
}

// The cache already contains unsigned addresses and ikernel disables guest
// address-authentication keys on hosts that implement them. The shared cache's
// authenticated branches, PAC/AUT, XPACD and most LDRAA are rewritten to plain forms when
// it is prepared, and XPACI and the stubs' BRAA where fwprep ran on a host without PAuth
// (tools/fwprep/cache.go: rewriteCode); what reaches here is the LDRAA whose offset no LDR
// takes, corecrypto, and code outside the cache (dyld, the programs).
bool address_pac(mcontext_t& m, uint32_t insn) {
  const uint32_t op = insn & 0xffffe000u;
  const uint32_t unary = insn & 0xffffffe0u;
  if (op == 0xdac10000u || (op == 0xdac12000u && ((insn >> 5) & 31) == 31) ||
      unary == 0xdac143e0u || unary == 0xdac147e0u) {
    m.pc += 4;  // PAC/AUT, their zero-modifier variants, and XPAC.
    return true;
  }

  const uint32_t branch = insn & 0xffdff800u;
  const bool reg_branch = branch == 0xd71f0800u ||
      (branch == 0xd61f0800u && (insn & 31) == 31);
  const bool ret = insn == 0xd65f0bffu || insn == 0xd65f0fffu;
  if (reg_branch || ret) {
    const unsigned reg = ret ? 30 : (insn >> 5) & 31;
    if (reg == 31) return false;
    const uint64_t target = m.regs[reg];
    if ((target & 3) || !vm::range_in_guest(target, 4)) return false;
    if (!ret && (insn & (1u << 21))) m.regs[30] = m.pc + 4;
    m.pc = target;
    return true;
  }

  if ((insn & 0xff200400u) != 0xf8200400u) return false;  // LDRAA/LDRAB.
  const unsigned rn = (insn >> 5) & 31;
  const unsigned rt = insn & 31;
  const bool write_back = insn & (1u << 11);
  if (write_back && rn == rt && rn != 31) return false;
  if (rn == 31 && (m.sp & 15)) return false;
  const int imm = static_cast<int>((insn >> 12) & 0x1ff) - static_cast<int>((insn >> 13) & 0x200);
  const uint64_t addr = (rn == 31 ? m.sp : m.regs[rn]) + imm * 8;
  uint64_t value;
  if (!vm::range_in_guest(addr, sizeof value)) return false;
  iovec local{&value, sizeof value};
  iovec remote{reinterpret_cast<void*>(addr), sizeof value};
  // A bad guest operand should fail without faulting in the host signal handler.
  const int saved_errno = errno;
  const auto bytes = process_vm_readv(getpid(), &local, 1, &remote, 1, 0);
  errno = saved_errno;
  if (bytes != sizeof value) return false;
  if (rt != 31) m.regs[rt] = value;
  if (write_back) {
    if (rn == 31) m.sp = addr;
    else m.regs[rn] = addr;
  }
  m.pc += 4;
  return true;
}

// LDAPR{B,H}: a load-acquire, done as LDAR's stronger one. The shared cache's are LDAR
// already where fwprep ran on a host without RCpc (tools/fwprep/cache.go); this is for the
// rest (corecrypto, dyld, the programs).
bool ldapr(mcontext_t& m, uint32_t insn) {
  const unsigned size = 1u << (insn >> 30);
  const unsigned rn = (insn >> 5) & 31;
  const unsigned rt = insn & 31;
  const uint64_t addr = rn == 31 ? m.sp : m.regs[rn];
  // What the hardware would fault on faults here too: unaligned, or not readable (looked at
  // without touching it, so as not to fault in the signal handler).
  if ((addr & (size - 1)) || !vm::range_in_guest(addr, size)) return false;
  uint64_t probe;
  iovec local{&probe, size};
  iovec remote{reinterpret_cast<void*>(addr), size};
  const int saved_errno = errno;
  const auto bytes = process_vm_readv(getpid(), &local, 1, &remote, 1, 0);
  errno = saved_errno;
  if (bytes != static_cast<ssize_t>(size)) return false;
  uint64_t value;
  switch (size) {
    case 1: value = __atomic_load_n(reinterpret_cast<uint8_t*>(addr), __ATOMIC_ACQUIRE); break;
    case 2: value = __atomic_load_n(reinterpret_cast<uint16_t*>(addr), __ATOMIC_ACQUIRE); break;
    case 4: value = __atomic_load_n(reinterpret_cast<uint32_t*>(addr), __ATOMIC_ACQUIRE); break;
    default: value = __atomic_load_n(reinterpret_cast<uint64_t*>(addr), __ATOMIC_ACQUIRE); break;
  }
  if (rt != 31) m.regs[rt] = value;
  m.pc += 4;
  return true;
}

// What the A20's code (arm64e.x1) has over the host's: PAC-LR and checked pointer arithmetic
// where fwprep left them (corecrypto, code made at run time), CSSC (a minimum, a maximum, a bit
// count: no plain instruction does one), and MTE's, which without tags are moves and no-ops.
bool x1(mcontext_t& m, uint32_t insn) {
  const unsigned rd = insn & 31, rn = (insn >> 5) & 31, rm = (insn >> 16) & 31;
  const bool wide = insn >> 31;
  const auto reg = [&](unsigned r) { return r == 31 ? 0 : wide ? m.regs[r] : m.regs[r] & 0xffffffffu; };
  const auto base = [&](unsigned r) { return r == 31 ? m.sp : m.regs[r]; };
  const auto set = [&](uint64_t v) {
    if (rd != 31) m.regs[rd] = wide ? v : v & 0xffffffffu;
    m.pc += 4;
    return true;
  };
  const auto set_base = [&](unsigned r, uint64_t v) { (r == 31 ? m.sp : m.regs[r]) = v; };
  // CSSC, one source: CTZ, CNT, ABS.
  switch (insn & 0x7ffffc00u) {
    case 0x5ac01800u: {
      const uint64_t v = reg(rn);
      return set(v ? std::countr_zero(v) : wide ? 64 : 32);
    }
    case 0x5ac01c00u: return set(std::popcount(reg(rn)));
    case 0x5ac02000u: {
      const uint64_t v = reg(rn);
      return set(v >> (wide ? 63 : 31) & 1 ? 0 - v : v);
    }
  }
  // CSSC, two sources (0x1ac06000..6c00) or an immediate (0x11c00000..cc0000): SMAX, UMAX,
  // SMIN, UMIN, in that order.
  const bool two = (insn & 0x7fe0f000u) == 0x1ac06000u, imm = (insn & 0x7ff00000u) == 0x11c00000u;
  if (two || imm) {
    const unsigned op = two ? (insn >> 10) & 3 : (insn >> 18) & 3;
    const uint64_t a = reg(rn);
    const int8_t imm8 = static_cast<int8_t>(insn >> 10);
    const uint64_t b = two ? reg(rm) : op & 1 ? static_cast<uint8_t>(imm8) : static_cast<uint64_t>(int64_t{imm8});
    const auto sgn = [&](uint64_t v) { return wide ? static_cast<int64_t>(v) : int64_t{static_cast<int32_t>(v)}; };
    switch (op) {
      case 0: return set(sgn(a) > sgn(b) ? a : b);
      case 1: return set(a > b ? a : b);
      case 2: return set(sgn(a) < sgn(b) ? a : b);
      default: return set(a < b ? a : b);
    }
  }
  // PAC-LR: signs and checks nothing without keys; its returns return.
  const uint32_t nokey = insn & 0xfffffbffu;
  if (nokey == 0xdac183feu || nokey == 0xdac1a3feu || nokey == 0xdac18bfeu || nokey == 0xdac1bbfeu ||
      (insn & 0xfffff81fu) == 0xdac1901eu || (insn & 0xffc0001fu) == 0xf380001fu) {
    m.pc += 4;
    return true;
  }
  if ((insn & 0xffc0001fu) == 0x5500001fu || ((insn & 0xfffffbe0u) == 0xd65f0be0u && rd != 31)) {
    if ((m.regs[30] & 3) || !vm::range_in_guest(m.regs[30], 4)) return false;
    m.pc = m.regs[30];
    return true;
  }
  // Checked pointer arithmetic: ADDPT, SUBPT, MADDPT, MSUBPT.
  if ((insn & 0xbfe0e000u) == 0x9a002000u) {
    const uint64_t v = (rm == 31 ? 0 : m.regs[rm]) << ((insn >> 10) & 7);
    set_base(rd, insn & (1u << 30) ? base(rn) - v : base(rn) + v);
    m.pc += 4;
    return true;
  }
  if ((insn & 0xffe00000u) == 0x9b600000u) {
    const unsigned ra = (insn >> 10) & 31;
    const uint64_t v = reg(rn) * reg(rm);
    return set(insn & (1u << 15) ? reg(ra) - v : reg(ra) + v);
  }
  // MTE: there are no tags. IRG, GMI, SUBP; ADDG, SUBG; STG and ST2G (STZG's zeroing is not
  // done: refused), LDG.
  if ((insn & 0xffe0fc00u) == 0x9ac01000u) {
    set_base(rd, base(rn));
    m.pc += 4;
    return true;
  }
  if ((insn & 0xffe0fc00u) == 0x9ac01400u) return set(reg(rm) | 1);
  if ((insn & 0xffe0fc00u) == 0x9ac00000u)
    return set(static_cast<uint64_t>((static_cast<int64_t>(base(rn) << 8) >> 8) - (static_cast<int64_t>(base(rm) << 8) >> 8)));
  if ((insn & 0xbfc0c000u) == 0x91800000u) {
    const uint64_t off = ((insn >> 16) & 63) * 16;
    set_base(rd, insn & (1u << 30) ? base(rn) - off : base(rn) + off);
    m.pc += 4;
    return true;
  }
  if ((insn & 0xff600000u) == 0xd9200000u && (insn & 0xc00u)) {
    const int64_t off = (static_cast<int64_t>(static_cast<uint64_t>(insn) << 43) >> 55) * 16;
    if ((insn & 0xc00u) != 0x800u) set_base(rn, base(rn) + off);
    m.pc += 4;
    return true;
  }
  if ((insn & 0xffe00c00u) == 0xd9600000u) {
    if (rd != 31) m.regs[rd] &= ~(0xfull << 56);
    m.pc += 4;
    return true;
  }
  return false;
}

}  // namespace

void init() {
  const unsigned long hwcap = getauxval(AT_HWCAP);
  g_jscvt = !(hwcap & HWCAP_JSCVT);
  g_address_pac = !(hwcap & HWCAP_PACA);
  g_generic_pac = !(hwcap & HWCAP_PACG);
  g_rcpc = !(hwcap & HWCAP_LRCPC);
  g_x1 = true;  // no phone's processor has PAC-LR or FEAT_CPA
  if (g_generic_pac && getrandom(g_generic_key.data(), sizeof g_generic_key, 0) != sizeof g_generic_key)
    fatal("cannot initialize software PACGA key");
  if (g_jscvt || g_address_pac || g_generic_pac || g_rcpc)
    ILOG(kLoad, "software ARM64 instructions:%s%s%s%s", g_jscvt ? " JSCVT" : "",
         g_address_pac ? " address PAuth" : "", g_generic_pac ? " PACGA" : "", g_rcpc ? " RCpc" : "");
}

// The host lets a guest read these counters only where its kernel enables them at EL0 (CNTKCTL_EL1),
// and Android leaves the physical counter off: a guest that times its frames reads CNTPCT_EL0 and
// takes SIGILL. Both counters count the same ticks at the same rate, so the physical one answers
// with the virtual one's reading, and CNTFRQ_EL0 with the host's rate.
static uint64_t host_counter() {
  uint64_t v;
  asm volatile("isb; mrs %0, cntvct_el0" : "=r"(v));
  return v;
}

static uint64_t host_frequency() {
  uint64_t f;
  asm volatile("mrs %0, cntfrq_el0" : "=r"(f));
  return f;
}

bool emulate(ucontext_t* uc) {
  auto& m = uc->uc_mcontext;
  uint32_t insn;
  memcpy(&insn, reinterpret_cast<void*>(m.pc), sizeof insn);
  // Before the feature flags: a host that has all of JSCVT, PAuth and RCpc still traps these.
  const uint32_t op = insn & 0xffffffe0u;
  if (op == 0xd53be000u ||  // mrs xN, CNTFRQ_EL0
      op == 0xd53be020u ||  // mrs xN, CNTPCT_EL0
      op == 0xd53be040u) {  // mrs xN, CNTVCT_EL0
    const unsigned rt = insn & 31;
    if (rt != 31) m.regs[rt] = op == 0xd53be000u ? host_frequency() : host_counter();
    m.pc += 4;
    return true;
  }
  const uint64_t at = m.pc;
  if (g_x1 && x1(m, insn)) {
    // --log missing: what is still done here, a thousand times the price of an instruction.
    static std::atomic<uint32_t> done{0};
    if (const uint32_t n = ++done; n % 5000 == 0)
      ILOG(kMissing, "isa: %u in software, the last %#x at %#llx", n, insn, (unsigned long long)at);
    return true;
  }
  if (!g_jscvt && !g_address_pac && !g_generic_pac && !g_rcpc) return false;
  if (g_jscvt && (insn & 0xfffffc00u) == 0x1e7e0000u)
    return jscvt(m, insn);
  if (g_generic_pac && (insn & 0xffe0fc00u) == 0x9ac03000u) {
    const unsigned rd = insn & 31;
    const unsigned rn = (insn >> 5) & 31;
    const unsigned rm = (insn >> 16) & 31;
    if (rd != 31) m.regs[rd] = generic_code(rn == 31 ? 0 : m.regs[rn], rm == 31 ? m.sp : m.regs[rm]);
    m.pc += 4;
    return true;
  }
  if (g_rcpc && (insn & 0x3ffffc00u) == 0x38bfc000u)
    return ldapr(m, insn);
  return g_address_pac && address_pac(m, insn);
}

}  // namespace idroid::isa_compat
