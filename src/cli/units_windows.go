package cli

const maxNameUnits = 255

func nameUnits(name string, buf *[maxNameUnits]uint16) (int, bool) {
	n := 0
	for _, r := range name {
		if r == 0 {
			return 0, false
		}
		units := 1
		if r >= 0x10000 {
			units = 2
		}
		if n+units > len(buf) {
			return 0, false
		}
		if units == 2 {
			r -= 0x10000
			buf[n] = uint16(0xd800 + r>>10)
			buf[n+1] = uint16(0xdc00 + r&0x3ff)
		} else {
			buf[n] = uint16(r)
		}
		n += units
	}
	return n, n > 0
}
