package zbits

import (
	"encoding/binary"
	"strings"

	"github.com/torlangballe/zed/zutil/zint"
	"github.com/torlangballe/zed/zutil/zmap"
)

// Bits is any signed or unsigned integer type used as a bitmask.
type Bits interface {
	zint.Integer | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

func CopyBit(to *int64, from int64, mask int64) {
	ChangeBits(to, mask, from&mask != 0)
}

func ChangeBits[N zint.Integer](all *N, mask N, on bool) {
	if on {
		*all |= mask
	} else {
		*all &= ^mask
	}
}

func HasAll[N zint.Integer](bits *N, mask N) bool {
	return (*bits & mask) == mask
}

func IntFromBits(data []byte, bits, startFromEnd int) int {
	up := zint.Max(0, startFromEnd-bits)
	mask := uint16((1<<bits - 1) << up)
	full := binary.BigEndian.Uint16(data)
	// fmt.Printf("GetIntFromBits: mask:%b full:%b bits:%d startfe:%d shift:%d and:%b %x %x\n", mask, full, bits, startFromEnd, up, full&mask, data[0], data[1])
	return int((full & mask) >> up)
}

func BoolFromBit(data byte, startFromEnd int) bool {
	return (data & (1 << startFromEnd)) != 0
}

func StringsToBits[N Bits](str string, m map[N]string, sep string) N {
	var out N
	if sep == "" {
		sep = "|"
	}
	for _, s := range strings.Split(str, sep) {
		out |= zmap.KeyForValue(m, s)
	}
	return out
}

func BitsToStrings[N Bits](n N, m map[N]string, sep string) string {
	var out string
	if sep == "" {
		sep = "|"
	}
	for bit, str := range m {
		if bit == 0 {
			continue
		}
		for b := range m {
			if b != bit && b > bit && b&bit == bit {
				continue // we don't output masks that have bigger composite masks
			}
		}
		if n&bit == bit {
			if out != "" {
				out += sep
			}
			out += str
		}
	}
	return out
}
