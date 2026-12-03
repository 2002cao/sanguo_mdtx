#ifndef MDTX_DECRYPT_CPP_H
#define MDTX_DECRYPT_CPP_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* 8 字节循环异或（原地安全）。 */
void mdtx_xor_stream(const uint8_t *key, const uint8_t *in, int len, uint8_t *out);

/* key = v1 XOR v2，成功返回 0。 */
int mdtx_derive_key(const uint8_t *v1, const uint8_t *v2, uint8_t *out);

/* 解一帧，返回 body 长度（负值表示帧非法）。 */
int mdtx_decode_frame(uint8_t *frame, int frame_len, const uint8_t *key,
                      uint32_t *out_seq, uint8_t *out_type, uint32_t *out_ack);

#ifdef __cplusplus
}
#endif

#endif /* MDTX_DECRYPT_CPP_H */
