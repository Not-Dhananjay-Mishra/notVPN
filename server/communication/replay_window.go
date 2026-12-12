package communication

const WindowSize = 256

type ReplayWindow struct {
	Highest uint32
	Bitmap  [4]uint64
}

func (rw *ReplayWindow) IsReplay(counter uint32) bool {
	if counter > rw.Highest {
		diff := counter - rw.Highest

		if diff >= WindowSize {
			rw.Bitmap = [4]uint64{}
		} else {
			wordShift := int(diff / 64)
			bitShift := diff % 64

			for i := len(rw.Bitmap) - 1; i >= 0; i-- {
				src := i - wordShift
				var value uint64

				if src >= 0 {
					value = rw.Bitmap[src] << bitShift

					if bitShift > 0 && src > 0 {
						value |= rw.Bitmap[src-1] >> (64 - bitShift)
					}
				}

				rw.Bitmap[i] = value
			}
		}

		rw.Bitmap[0] |= 1
		rw.Highest = counter
		return false
	}

	diff := rw.Highest - counter

	if diff >= WindowSize {
		return true
	}

	index := diff / 64
	mask := uint64(1) << (diff % 64)

	if rw.Bitmap[index]&mask != 0 {
		return true
	}

	rw.Bitmap[index] |= mask
	return false
}
