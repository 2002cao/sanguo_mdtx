// decrypt.cpp —— C++ 实现的独立自测程序（不参与 cgo 构建）
//
// 编译 & 运行：
//   g++ -std=c++17 -O2 -I.. decrypt.cpp -DMDTX_STANDALONE -o cpp_selftest
//   ./cpp_selftest
//
// 用真实抓包里的数据做断言：握手 V1/V2 → 密钥 → 解出登录请求。
#include <cstdio>
#include <cstring>
#include <string>
#include <vector>

#include "decrypt.hpp"

#ifdef MDTX_STANDALONE

static int g_failed = 0;

static void ExpectEq(const char *name, const uint8_t *got, const uint8_t *want,
                     std::size_t n) {
    if (std::memcmp(got, want, n) != 0) {
        std::printf("[FAIL] %s\n  got : ", name);
        for (std::size_t i = 0; i < n; ++i) std::printf("%02x", got[i]);
        std::printf("\n  want: ");
        for (std::size_t i = 0; i < n; ++i) std::printf("%02x", want[i]);
        std::printf("\n");
        ++g_failed;
        return;
    }
    std::printf("[ OK ] %s\n", name);
}

int main() {
    // 握手明文里的两个 8 字节值（来自登录.pcapng 的 S2C#0）
    const uint8_t v1[8] = {0x4d, 0x37, 0xe0, 0x5e, 0x7f, 0x5e, 0x09, 0x00};
    const uint8_t v2[8] = {0x1b, 0xa1, 0xd7, 0x54, 0x26, 0xcb, 0x08, 0x00};
    const uint8_t want[8] = {0x56, 0x96, 0x37, 0x0a, 0x59, 0x95, 0x01, 0x00};

    uint8_t key[8] = {0};
    mdtx::DeriveKey(v1, v2, key);
    ExpectEq("derive key = V1^V2", key, want, 8);

    // 用该密钥解一帧真实密文（登录服首条加密帧的 body 前 16 字节）
    uint8_t frame[2 + 9 + 16] = {0};
    frame[0] = 0x00;
    frame[1] = 0x19;  // len = 25 = 9 + 16
    frame[2 + 4] = 0x02;  // 头部 type = 2（无序号消息）
    const uint8_t cipher[16] = {0x56, 0x93, 0x3e, 0x0a, 0x59, 0x95, 0x01, 0x00,
                                0x56, 0x96, 0x37, 0x0a, 0x59, 0x95, 0x01, 0x00};
    std::memcpy(frame + 2 + 9, cipher, 16);

    uint32_t seq = 0, ack = 0;
    uint8_t type = 0;
    int n = mdtx::DecodeFrame(frame, sizeof(frame), key, &seq, &type, &ack);
    if (n != 16) {
        std::printf("[FAIL] decode length %d\n", n);
        ++g_failed;
    } else {
        // 明文应为 00 05 09 00 00 00 00 00 ...（msgid=0x0905 登录请求）
        const uint8_t want_plain[8] = {0x00, 0x05, 0x09, 0x00,
                                       0x00, 0x00, 0x00, 0x00};
        ExpectEq("decode body", frame + 2 + 9, want_plain, 8);
        if (type != 0x02) {
            std::printf("[FAIL] frame type = %u\n", type);
            ++g_failed;
        } else {
            std::printf("[ OK ] frame type = 2\n");
        }
    }

    std::printf(g_failed == 0 ? "\nALL PASS\n" : "\n%d FAILED\n", g_failed);
    return g_failed == 0 ? 0 : 1;
}

#endif  // MDTX_STANDALONE

