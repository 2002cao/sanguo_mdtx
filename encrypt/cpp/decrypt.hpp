// decrypt.hpp —— 协议报文体混淆层的 C++ 实现（独立于 Go，可单独编译验证）
//
// 协议要点（2026-11-29 抓包逆向结果）：
//   - 帧： [u16 BE len][u32 BE seq][u8 type][u32 BE ack][body]
//     len 不含自身，等于 9 + len(body)
//   - body：与 8 字节密钥循环异或
//   - 密钥：握手明文里服务端下发 V1、V2，key = V1 XOR V2
#ifndef MDTX_DECRYPT_HPP
#define MDTX_DECRYPT_HPP

#include <cstdint>
#include <cstddef>
#include <cstring>
#include <vector>

namespace mdtx {

constexpr int kKeySize = 8;
constexpr int kHeaderSize = 9;

// 8 字节循环异或；in/out 可以相同（原地）。
inline void XorStream(const uint8_t key[kKeySize], const uint8_t *in,
                      std::size_t len, uint8_t *out) {
    std::size_t i = 0;
    for (; i + kKeySize <= len; i += kKeySize) {
        for (int j = 0; j < kKeySize; ++j) {
            out[i + j] = static_cast<uint8_t>(in[i + j] ^ key[j]);
        }
    }
    for (std::size_t j = 0; i < len; ++i, ++j) {
        out[i] = static_cast<uint8_t>(in[i] ^ key[j]);
    }
}

// key = v1 XOR v2
inline void DeriveKey(const uint8_t v1[kKeySize], const uint8_t v2[kKeySize],
                      uint8_t out[kKeySize]) {
    for (int i = 0; i < kKeySize; ++i) {
        out[i] = static_cast<uint8_t>(v1[i] ^ v2[i]);
    }
}

// 解析帧头并原地解密 body。返回 body 长度，负值表示帧非法。
inline int DecodeFrame(uint8_t *frame, int frame_len, const uint8_t key[kKeySize],
                       uint32_t *out_seq, uint8_t *out_type, uint32_t *out_ack) {
    if (!frame || frame_len < 2 + kHeaderSize || !key) {
        return -1;
    }
    const int body_len = (frame[0] << 8) | frame[1];  // 大端 u16
    if (body_len < kHeaderSize || 2 + body_len > frame_len) {
        return -1;
    }
    const uint8_t *h = frame + 2;
    if (out_seq) {
        *out_seq = (static_cast<uint32_t>(h[0]) << 24) |
                   (static_cast<uint32_t>(h[1]) << 16) |
                   (static_cast<uint32_t>(h[2]) << 8) | h[3];
    }
    if (out_type) {
        *out_type = h[4];
    }
    if (out_ack) {
        *out_ack = (static_cast<uint32_t>(h[5]) << 24) |
                   (static_cast<uint32_t>(h[6]) << 16) |
                   (static_cast<uint32_t>(h[7]) << 8) | h[8];
    }
    const int n = body_len - kHeaderSize;
    XorStream(key, frame + 2 + kHeaderSize, static_cast<std::size_t>(n),
              frame + 2 + kHeaderSize);
    return n;
}

// 面向对象的封装，便于单元测试或嵌入其它 C++ 程序。
class XorCipher {
public:
    explicit XorCipher(const uint8_t key[kKeySize]) {
        std::memcpy(key_, key, kKeySize);
    }

    void Decrypt(uint8_t *buf, std::size_t len) const {
        XorStream(key_, buf, len, buf);
    }

    void Encrypt(uint8_t *buf, std::size_t len) const {
        XorStream(key_, buf, len, buf);
    }

    std::vector<uint8_t> DecryptCopy(std::vector<uint8_t> data) const {
        Decrypt(data.data(), data.size());
        return data;
    }

    const uint8_t *key() const { return key_; }

private:
    uint8_t key_[kKeySize];
};

}  // namespace mdtx

#endif  // MDTX_DECRYPT_HPP
