/*
 * C++ 侧实现（供 cgo 调用）。
 *
 * 真正的算法在 cpp/decrypt.hpp（头文件里的 mdtx::XorCipher 类），
 * 本文件只提供 C ABI 包装，避免 cgo 处理 C++ 名字修饰。
 *
 * 单独编译自测：
 *   g++ -std=c++17 -I. cpp/decrypt.cpp decrypt_cpp.cpp -DMDTX_STANDALONE -o cpp_test
 */
#include <stdint.h>
#include <stddef.h>

#include "cpp/decrypt.hpp"

extern "C" {

/* 8 字节循环异或，支持原地（in == out）。 */
void mdtx_xor_stream(const uint8_t *key, const uint8_t *in, int len, uint8_t *out) {
    if (!key || !in || !out || len <= 0) {
        return;
    }
    mdtx::XorStream(key, in, static_cast<size_t>(len), out);
}

/* key = v1 XOR v2，成功返回 0。 */
int mdtx_derive_key(const uint8_t *v1, const uint8_t *v2, uint8_t *out) {
    if (!v1 || !v2 || !out) {
        return -1;
    }
    mdtx::DeriveKey(v1, v2, out);
    return 0;
}

/* 解一帧：[u16 BE len][u32 seq][u8 type][u32 ack][body]
 * body 原地异或，返回 body 长度；帧非法返回负值。
 * 供 C++ 侧独立验证协议用。 */
int mdtx_decode_frame(uint8_t *frame, int frame_len, const uint8_t *key,
                      uint32_t *out_seq, uint8_t *out_type, uint32_t *out_ack) {
    return mdtx::DecodeFrame(frame, frame_len, key, out_seq, out_type, out_ack);
}

} /* extern "C" */
