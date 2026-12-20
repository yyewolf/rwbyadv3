package banner

// Number writes n with thin groups of three digits: 12 500.
func Number(n int64) string { return itoa(n) }

// compactSuffixes names each thousand group, 10^3 K through 10^18 Qi, the
// full int64 range.
var compactSuffixes = []string{"", "K", "M", "B", "T", "Qa", "Qi"}

// Compact minifies big amounts to three significant figures, like the web's
// formatLienCompact: below 10,000 it is Number, from 10,000 up it is
// 10.0K, 12.4K, 1.00M and so on, so a tile never truncates a wallet.
func Compact(n int64) string {
	abs := n
	neg := abs < 0
	if neg {
		abs = -abs
	}
	if abs < 10_000 {
		return Number(n)
	}

	// Round to three significant figures before choosing the suffix, so
	// 999 999 reads 1.00M, not 1 000K.
	group0 := 0
	for r := abs; r >= 1_000; r /= 10 {
		group0++
	}
	scale := pow10(group0)
	rounded := (abs + scale/2) / scale * scale

	digits := 1
	for r := rounded; r >= 10; r /= 10 {
		digits++
	}
	group := (digits - 1) / 3
	scale = pow10(group * 3)

	// The mantissa scaled by 1000: two whole digits keep one decimal,
	// one keeps two, three keep none.
	v1000 := rounded / (scale / 1000)
	ipart := v1000 / 1000
	fpart := v1000 % 1000
	idigits := 1
	for r := ipart; r >= 10; r /= 10 {
		idigits++
	}

	s := itoa(ipart)
	if frac := 3 - idigits; frac > 0 {
		pad := []byte{byte('0' + fpart/100%10), byte('0' + fpart/10%10), byte('0' + fpart%10)}
		s += "." + string(pad[:frac])
	}
	if neg {
		s = "-" + s
	}
	return s + compactSuffixes[group]
}

func pow10(n int) int64 {
	p := int64(1)
	for i := 0; i < n; i++ {
		p *= 10
	}
	return p
}

func itoa(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	var digits []byte
	for i := 0; ; i++ {
		if i > 0 && i%3 == 0 {
			digits = append(digits, ' ')
		}
		digits = append(digits, byte('0'+n%10))
		n /= 10
		if n == 0 {
			break
		}
	}
	if neg {
		digits = append(digits, '-')
	}
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits)
}
