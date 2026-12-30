// SPDX-License-Identifier: LGPL-3.0-or-later
package oem

import (
	"errors"
	"io/fs"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

var (
	ErrInvalidSequence = errors.New("oem: invalid byte sequence")
	ErrUnrepresentable = errors.New("oem: rune is not representable")
)

type codec interface {
	Decode([]byte) ([]byte, error)
	Encode([]byte) ([]byte, error)
}

// Codec is an immutable DOS OEM codec and is safe for concurrent use.
// Codepage zero is accepted by Lookup as an explicit request for CP437; there
// is no process-global default code page.
type Codec struct {
	codepage uint32
	maxBytes int
	codec    codec
}

func (codec *Codec) Codepage() uint32 { return codec.codepage }

func (codec *Codec) Decode(value []byte) ([]byte, error) {
	return codec.codec.Decode(value)
}

func (codec *Codec) Encode(value []byte) ([]byte, error) {
	if !utf8.Valid(value) {
		return nil, encoding.ErrInvalidUTF8
	}
	return codec.codec.Encode(value)
}

// EncodeUpperRune applies simple Unicode uppercasing when the uppercase rune
// exists in the selected page. If it does not, the representable original is
// retained, matching the codepage-local case behavior used by microvfs C.
func (codec *Codec) EncodeUpperRune(value rune) ([]byte, bool) {
	upper := unicode.ToUpper(value)
	if codec.codepage == MSXInternationalWestern && value == 'ß' {
		upper = 'ẞ'
	}
	encoded, err := codec.Encode([]byte(string(upper)))
	if err == nil && len(encoded) >= 1 && len(encoded) <= codec.maxBytes {
		return encoded, true
	}
	if upper != value {
		encoded, err = codec.Encode([]byte(string(value)))
		if err == nil && len(encoded) >= 1 && len(encoded) <= codec.maxBytes {
			return encoded, true
		}
	}
	return nil, false
}

// GlyphLen returns the byte length of the first complete OEM glyph. It tries
// complete decoder units, so an ASCII-looking DBCS trail byte is never treated
// as a path separator or split from its lead byte.
func (codec *Codec) GlyphLen(value []byte) (int, bool) {
	limit := min(len(value), codec.maxBytes)
	for size := 1; size <= limit; size++ {
		decoded, err := codec.Decode(value[:size])
		if err != nil || !utf8.Valid(decoded) || utf8.RuneCount(decoded) != 1 {
			continue
		}
		decodedRune, _ := utf8.DecodeRune(decoded)
		if decodedRune == utf8.RuneError {
			continue
		}
		return size, true
	}
	return 0, false
}

type textCodec struct{ encoding.Encoding }

func (codec textCodec) Decode(value []byte) ([]byte, error) {
	return codec.NewDecoder().Bytes(value)
}

func (codec textCodec) Encode(value []byte) ([]byte, error) {
	return codec.NewEncoder().Bytes(value)
}

type singleByteCodec [128]rune

func (codec *singleByteCodec) Decode(value []byte) ([]byte, error) {
	runes := make([]rune, 0, len(value))
	for _, encoded := range value {
		if encoded < 0x80 {
			runes = append(runes, rune(encoded))
		} else {
			runes = append(runes, codec[encoded-0x80])
		}
	}
	return []byte(string(runes)), nil
}

type cpTable struct {
	dec [256]rune
	enc map[rune]byte
}

func newCPTable(dec [256]rune) *cpTable {
	table := &cpTable{dec: dec, enc: make(map[rune]byte, 256)}
	for value := 255; value >= 0; value-- {
		if dec[value] != utf8.RuneError {
			table.enc[dec[value]] = byte(value)
		}
	}
	return table
}

func (table *cpTable) Decode(value []byte) ([]byte, error) {
	runes := make([]rune, 0, len(value))
	for _, encoded := range value {
		decoded := table.dec[encoded]
		if decoded == utf8.RuneError {
			return nil, ErrInvalidSequence
		}
		runes = append(runes, decoded)
	}
	return []byte(string(runes)), nil
}

func (table *cpTable) Encode(value []byte) ([]byte, error) {
	if !utf8.Valid(value) {
		return nil, encoding.ErrInvalidUTF8
	}
	result := make([]byte, 0, utf8.RuneCount(value))
	for _, decoded := range string(value) {
		encoded, found := table.enc[decoded]
		if !found {
			return nil, ErrUnrepresentable
		}
		result = append(result, encoded)
	}
	return result, nil
}

func (codec *singleByteCodec) Encode(value []byte) ([]byte, error) {
	runes := []rune(string(value))
	result := make([]byte, 0, len(runes))
	for _, decoded := range runes {
		if decoded < 0x80 {
			result = append(result, byte(decoded))
			continue
		}
		found := false
		for index, candidate := range codec {
			if candidate == decoded {
				result = append(result, byte(index+0x80))
				found = true
				break
			}
		}
		if !found {
			return nil, encoding.ErrInvalidUTF8
		}
	}
	return result, nil
}

// Codepages returns every supported canonical code page in ascending order.
// The returned slice is independent and may be modified by the caller.
func Codepages() []uint32 {
	return []uint32{437, 737, 775, 850, 852, 855, 857, 858, 860, 861, 862, 863,
		864, 865, 866, 869, 878, 897, 932, 936, 949, 950, 1125, 1131, 1167, 1168, MSXInternational, MSXYamahaRussian, MSXAstraCyrillic, MSXInternationalWestern}
}

// Lookup returns an immutable codec. Codepage zero selects CP437 for this
// call; it does not set an ambient default. Unknown pages return fs.ErrInvalid.
// Decode reports ErrInvalidSequence for undefined table bytes or an error from
// the underlying x/text decoder. Encode reports ErrUnrepresentable for custom
// tables or an error from x/text, including encoding.ErrInvalidUTF8.
//
// The registry contains the OEM pages used by
// existing microvfs media plus the real DOS OEM/DBCS pages validated by the
// name corpus. The registry excludes Windows ANSI aliases.
func Lookup(codepage uint32) (*Codec, error) {
	canonical := codepage
	if canonical == 0 {
		canonical = 437
	}
	var implementation codec
	maxBytes := 1
	switch codepage {
	case MSXInternational:
		implementation = msxInternationalPage
	case MSXYamahaRussian:
		implementation = msxYamahaRussianPage
	case MSXAstraCyrillic:
		implementation = msxAstraCyrillicPage
	case MSXInternationalWestern:
		implementation = msxInternationalWesternPage
	case 0, 437:
		implementation = textCodec{charmap.CodePage437}
	case 737:
		implementation = cp737Table
	case 775:
		implementation = cp775Table
	case 850:
		implementation = textCodec{charmap.CodePage850}
	case 852:
		implementation = textCodec{charmap.CodePage852}
	case 855:
		implementation = textCodec{charmap.CodePage855}
	case 857:
		implementation = cp857Table
	case 858:
		implementation = textCodec{charmap.CodePage858}
	case 860:
		implementation = textCodec{charmap.CodePage860}
	case 861:
		implementation = cp861Table
	case 862:
		implementation = textCodec{charmap.CodePage862}
	case 863:
		implementation = textCodec{charmap.CodePage863}
	case 864:
		implementation = cp864Table
	case 865:
		implementation = textCodec{charmap.CodePage865}
	case 866:
		implementation = textCodec{charmap.CodePage866}
	case 869:
		implementation = cp869Table
	case 878:
		implementation = textCodec{charmap.KOI8R}
	case 897, 932:
		implementation, maxBytes = textCodec{japanese.ShiftJIS}, 2
	case 936:
		implementation, maxBytes = textCodec{simplifiedchinese.GBK}, 2
	case 949:
		implementation, maxBytes = textCodec{korean.EUCKR}, 2
	case 950:
		implementation, maxBytes = textCodec{traditionalchinese.Big5}, 2
	case 1125:
		implementation = &cp1125
	case 1131:
		implementation = &cp1131
	case 1167:
		implementation = &cp1167
	case 1168:
		implementation = textCodec{charmap.KOI8U}
	default:
		return nil, fs.ErrInvalid
	}
	return &Codec{codepage: canonical, maxBytes: maxBytes, codec: implementation}, nil
}

var cp1125 = singleByteCodec{
	0x0410, 0x0411, 0x0412, 0x0413, 0x0414, 0x0415, 0x0416, 0x0417,
	0x0418, 0x0419, 0x041a, 0x041b, 0x041c, 0x041d, 0x041e, 0x041f,
	0x0420, 0x0421, 0x0422, 0x0423, 0x0424, 0x0425, 0x0426, 0x0427,
	0x0428, 0x0429, 0x042a, 0x042b, 0x042c, 0x042d, 0x042e, 0x042f,
	0x0430, 0x0431, 0x0432, 0x0433, 0x0434, 0x0435, 0x0436, 0x0437,
	0x0438, 0x0439, 0x043a, 0x043b, 0x043c, 0x043d, 0x043e, 0x043f,
	0x2591, 0x2592, 0x2593, 0x2502, 0x2524, 0x2561, 0x2562, 0x2556,
	0x2555, 0x2563, 0x2551, 0x2557, 0x255d, 0x255c, 0x255b, 0x2510,
	0x2514, 0x2534, 0x252c, 0x251c, 0x2500, 0x253c, 0x255e, 0x255f,
	0x255a, 0x2554, 0x2569, 0x2566, 0x2560, 0x2550, 0x256c, 0x2567,
	0x2568, 0x2564, 0x2565, 0x2559, 0x2558, 0x2552, 0x2553, 0x256b,
	0x256a, 0x2518, 0x250c, 0x2588, 0x2584, 0x258c, 0x2590, 0x2580,
	0x0440, 0x0441, 0x0442, 0x0443, 0x0444, 0x0445, 0x0446, 0x0447,
	0x0448, 0x0449, 0x044a, 0x044b, 0x044c, 0x044d, 0x044e, 0x044f,
	0x0401, 0x0451, 0x0490, 0x0491, 0x0404, 0x0454, 0x0406, 0x0456,
	0x0407, 0x0457, 0x00f7, 0x00b1, 0x2116, 0x00a4, 0x25a0, 0x00a0,
}

var cp1131 = singleByteCodec{
	0x0410, 0x0411, 0x0412, 0x0413, 0x0414, 0x0415, 0x0416, 0x0417,
	0x0418, 0x0419, 0x041a, 0x041b, 0x041c, 0x041d, 0x041e, 0x041f,
	0x0420, 0x0421, 0x0422, 0x0423, 0x0424, 0x0425, 0x0426, 0x0427,
	0x0428, 0x0429, 0x042a, 0x042b, 0x042c, 0x042d, 0x042e, 0x042f,
	0x0430, 0x0431, 0x0432, 0x0433, 0x0434, 0x0435, 0x0436, 0x0437,
	0x0438, 0x0439, 0x043a, 0x043b, 0x043c, 0x043d, 0x043e, 0x043f,
	0x2591, 0x2592, 0x2593, 0x2502, 0x2524, 0x2561, 0x2562, 0x2556,
	0x2555, 0x2563, 0x2551, 0x2557, 0x255d, 0x255c, 0x255b, 0x2510,
	0x2514, 0x2534, 0x252c, 0x251c, 0x2500, 0x253c, 0x255e, 0x255f,
	0x255a, 0x2554, 0x2569, 0x2566, 0x2560, 0x2550, 0x256c, 0x2567,
	0x2568, 0x2564, 0x2565, 0x2559, 0x2558, 0x2552, 0x2553, 0x256b,
	0x256a, 0x2518, 0x250c, 0x2588, 0x2584, 0x258c, 0x2590, 0x2580,
	0x0440, 0x0441, 0x0442, 0x0443, 0x0444, 0x0445, 0x0446, 0x0447,
	0x0448, 0x0449, 0x044a, 0x044b, 0x044c, 0x044d, 0x044e, 0x044f,
	0x0401, 0x0451, 0x0404, 0x0454, 0x0407, 0x0457, 0x040e, 0x045e,
	0x0406, 0x0456, 0x00b7, 0x00a4, 0x0490, 0x0491, 0x2219, 0x00a0,
}

var cp1167 = singleByteCodec{
	0x2500, 0x2502, 0x250c, 0x2510, 0x2514, 0x2518, 0x251c, 0x2524,
	0x252c, 0x2534, 0x253c, 0x2580, 0x2584, 0x2588, 0x258c, 0x2590,
	0x2591, 0x2592, 0x2593, 0x201c, 0x25a0, 0x2219, 0x201d, 0x2014,
	0x2116, 0x2122, 0x00a0, 0x00bb, 0x00ae, 0x00ab, 0x00b7, 0x00a4,
	0x2550, 0x2551, 0x2552, 0x0451, 0x0454, 0x2554, 0x0456, 0x0457,
	0x2557, 0x2558, 0x2559, 0x255a, 0x255b, 0x0491, 0x045e, 0x255e,
	0x255f, 0x2560, 0x2561, 0x0401, 0x0404, 0x2563, 0x0406, 0x0407,
	0x2566, 0x2567, 0x2568, 0x2569, 0x256a, 0x0490, 0x040e, 0x00a9,
	0x044e, 0x0430, 0x0431, 0x0446, 0x0434, 0x0435, 0x0444, 0x0433,
	0x0445, 0x0438, 0x0439, 0x043a, 0x043b, 0x043c, 0x043d, 0x043e,
	0x043f, 0x044f, 0x0440, 0x0441, 0x0442, 0x0443, 0x0436, 0x0432,
	0x044c, 0x044b, 0x0437, 0x0448, 0x044d, 0x0449, 0x0447, 0x044a,
	0x042e, 0x0410, 0x0411, 0x0426, 0x0414, 0x0415, 0x0424, 0x0413,
	0x0425, 0x0418, 0x0419, 0x041a, 0x041b, 0x041c, 0x041d, 0x041e,
	0x041f, 0x042f, 0x0420, 0x0421, 0x0422, 0x0423, 0x0416, 0x0412,
	0x042c, 0x042b, 0x0417, 0x0428, 0x042d, 0x0429, 0x0427, 0x042a,
}
