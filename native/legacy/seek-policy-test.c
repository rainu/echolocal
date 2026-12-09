// SPDX-License-Identifier: AGPL-3.0-or-later
// Link with the same FFmpeg build as decoder.c; run on the target platform.
#define main legacy_decoder_main
#include "decoder.c"
#undef main
#include <assert.h>

int main(void) {
    start_us = 0;
    assert(!audio_prefix(0, 100));
    start_us = 6000000;
    assert(!audio_prefix(AV_NOPTS_VALUE, 100));
    assert(!audio_prefix(start_us, 100));
    assert(!audio_prefix(start_us + 1, 100));
    assert(!audio_prefix(0, -1));
    assert(!audio_prefix(0, 65537));
    for (int i = 0; i < 8; i++)
        assert(audio_prefix(0, 100));
    assert(!audio_prefix(0, 100));
    seek_rejected_packets = seek_rejected_bytes = 0;
    assert(audio_prefix(0, 65536));
    assert(!audio_prefix(0, 1));
    seek_rejected_packets = seek_rejected_bytes = 0;
    audio_started = 1;
    assert(!audio_prefix(0, 100));
    puts("seek prefix bounds: PASS");
    return 0;
}
