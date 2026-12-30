// SPDX-License-Identifier: LGPL-3.0-or-later
package oem

import (
	"io/fs"
	"unicode/utf8"
)

// These private identifiers name MSX video character sets, not registered IBM
// OEM pages. The Russian Yamaha table is distinct from CP866 and KOI8-R.
const (
	MSXInternational uint32 = 0x10000
	MSXYamahaRussian uint32 = 0x10001
	// MSXAstraCyrillic is the Astra-based extension; FF remains cursor scratch.
	MSXAstraCyrillic uint32 = 0x10002
	// MSXInternationalWestern extends International for DE/FR/IT; FF remains scratch.
	MSXInternationalWestern uint32 = 0x10003
)

// Character identities only, no firmware code or font bitmaps. Tables follow
// MSX Technical Data Book section 5.2.2 and the Russian Yamaha glyph order.
var msxGraphics = [...]rune{
	'\u00a0', '☺', '☻', '♥', '♦', '♣', '♠', '•',
	'◘', '○', '◙', '♂', '♀', '♪', '♫', '☼',
	'⟊', '┴', '┬', '┤', '├', '┼', '│', '─',
	'┌', '┐', '└', '┘', '╳', '╱', '╲', '\U0001fbaf',
}

var msxInternational = [...]rune{
	'Ç', 'ü', 'é', 'â', 'ä', 'à', 'å', 'ç', 'ê', 'ë', 'è', 'ï', 'î', 'ì', 'Ä', 'Å',
	'É', 'æ', 'Æ', 'ô', 'ö', 'ò', 'û', 'ù', 'ÿ', 'Ö', 'Ü', '¢', '£', '¥', '₧', 'ƒ',
	'á', 'í', 'ó', 'ú', 'ñ', 'Ñ', 'ª', 'º', '¿', '⌐', '¬', '½', '¼', '¡', '«', '»',
	'Ã', 'ã', 'Ĩ', 'ĩ', 'Õ', 'õ', 'Ũ', 'ũ', 'Ĳ', 'ĳ', '¾', '∽', '◊', '‰', '¶', '§',
	'▂', '▚', '▆', '\U0001fb82', '▬', '\U0001fb85', '▎', '▞',
	'▊', '\U0001fb87', '\U0001fb8a', '\U0001fb98', '\U0001fb99', '\U0001fb6d', '\U0001fb6f', '\U0001fb6c',
	'\U0001fb6e', '\U0001fb9a', '\U0001fb9b', '▘', '▗', '▝', '▖', '\U0001fb96',
	'Δ', '‡', 'ω', '█', '▄', '▌', '▐', '▀',
	'α', 'ß', 'Γ', 'π', 'Σ', 'σ', 'µ', 'τ', 'Φ', 'Θ', 'Ω', 'δ', '∞', '⌀', '∈', '∩',
	'≡', '±', '≥', '≤', '⌠', '⌡', '÷', '≈', '°', '∙', '·', '√', 'ⁿ', '²', '■',
}

func msxGlyphs(russian bool) [256]rune {
	var glyphs [256]rune
	for i := range glyphs {
		glyphs[i] = utf8.RuneError
	}
	copy(glyphs[:], msxGraphics[:])
	for i := 0x20; i < 0x7f; i++ {
		glyphs[i] = rune(i)
	}
	copy(glyphs[0x80:], msxInternational[:])
	if russian {
		copy(glyphs[0x80:0xbf], msxInternational[0x40:])
		glyphs[0xbf] = '¤'
		copy(glyphs[0xc0:], []rune("юабцдефгхийклмнопярстужвьызшэщчъЮАБЦДЕФГХИЙКЛМНОПЯРСТУЖВЬЫЗШЭЩЧ"))
	}
	return glyphs
}

func astraCyrillicGlyphs() [256]rune {
	glyphs := msxGlyphs(true)
	for code, r := range map[byte]rune{0xa0: 'Ъ', 0xa3: 'ё', 0xb3: 'Ё',
		0xa4: 'є', 0xb4: 'Є', 0xa6: 'і', 0xb6: 'І', 0xa7: 'ї', 0xb7: 'Ї',
		0xad: 'ґ', 0xbd: 'Ґ', 0xae: 'ў', 0xbe: 'Ў'} {
		glyphs[code] = r
	}
	return glyphs
}

func internationalWesternGlyphs() [256]rune {
	glyphs := msxGlyphs(false)
	glyphs[0xe0] = 'À'
	glyphs[0xe2] = 'Á'
	glyphs[0xe3] = 'Â'
	glyphs[0xe4] = 'È'
	glyphs[0xe5] = 'Ê'
	glyphs[0xe6] = 'Ë'
	glyphs[0xe7] = 'Ì'
	glyphs[0xe8] = 'Í'
	glyphs[0xe9] = 'Î'
	glyphs[0xea] = 'Ï'
	glyphs[0xeb] = 'Ò'
	glyphs[0xec] = 'Ó'
	glyphs[0xed] = 'Ô'
	glyphs[0xee] = 'Ù'
	glyphs[0xef] = 'Ú'
	glyphs[0xf0] = 'Û'
	glyphs[0xf1] = 'Ý'
	glyphs[0xf2] = 'ý'
	glyphs[0xf3] = 'Ÿ'
	glyphs[0xf4] = 'Œ'
	glyphs[0xf5] = 'œ'
	glyphs[0xf7] = 'ẞ'
	glyphs[0xf9] = '€'
	glyphs[0xfb] = '´'
	glyphs[0xfc] = '¨'
	return glyphs
}

var msxInternationalWesternGlyphs = internationalWesternGlyphs()
var msxInternationalWesternPage = msxTextPage(msxInternationalWesternGlyphs)

var msxAstraCyrillicGlyphs = astraCyrillicGlyphs()
var msxAstraCyrillicPage = msxTextPage(msxAstraCyrillicGlyphs)

var msxInternationalGlyphs = msxGlyphs(false)
var msxYamahaRussianGlyphs = msxGlyphs(true)

// MSXGlyphs returns an independent video glyph map. Low graphics require BIOS
// escape sequences; they are not ASCII control characters in a text stream.
func MSXGlyphs(codepage uint32) ([256]rune, error) {
	switch codepage {
	case MSXInternational:
		return msxInternationalGlyphs, nil
	case MSXYamahaRussian:
		return msxYamahaRussianGlyphs, nil
	case MSXAstraCyrillic:
		return msxAstraCyrillicGlyphs, nil
	case MSXInternationalWestern:
		return msxInternationalWesternGlyphs, nil
	default:
		return [256]rune{}, fs.ErrInvalid
	}
}

func msxTextPage(glyphs [256]rune) *cpTable {
	// DOS strings retain ASCII controls, including tabs in command tails.
	// Filename validation independently refuses these low bytes.
	for i := 0; i < 0x20; i++ {
		glyphs[i] = rune(i)
	}
	return newCPTable(glyphs)
}

var msxInternationalPage = msxTextPage(msxInternationalGlyphs)
var msxYamahaRussianPage = msxTextPage(msxYamahaRussianGlyphs)
