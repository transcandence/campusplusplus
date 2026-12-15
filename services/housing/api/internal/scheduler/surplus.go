package scheduler

func (c *planContext) reallocateSurplus(
	morning, afternoon map[int64]int,
	maxMoves int,
) (moves int, capReached bool) {
	if maxMoves <= 0 {
		return 0, false
	}

	minDays := make(map[int64]int, len(c.resIDs))
	for _, id := range c.resIDs {
		minDays[id] = c.commonHalfDaysNeeded(id)
	}

	for move := 0; move < maxMoves; move++ {
		rejected := c.rejectedCounts(morning, afternoon)

		receiver := int64(0)
		bestRejected := 0
		for _, id := range c.resIDs {
			if rejected[id] > bestRejected {
				receiver, bestRejected = id, rejected[id]
			}
		}
		if bestRejected == 0 {
			return moves, false
		}

		bestDeltaAccepted := 0
		bestDeltaUnderfilled := 0
		bestHalf := Block("")
		bestDonor := int64(0)

		tryMove := func(half Block, donor int64) {
			alloc := morning
			if half == BlockAfternoon {
				alloc = afternoon
			}
			if alloc[donor] <= 0 {
				return
			}
			if morning[donor]+afternoon[donor]-1 < minDays[donor] {
				return
			}
			if rejected[donor] != 0 {
				return
			}

			oldDonor := c.evaluateResidence(donor, morning[donor], afternoon[donor])
			oldReceiver := c.evaluateResidence(receiver, morning[receiver], afternoon[receiver])

			alloc[donor]--
			alloc[receiver]++
			newDonor := c.evaluateResidence(donor, morning[donor], afternoon[donor])
			newReceiver := c.evaluateResidence(receiver, morning[receiver], afternoon[receiver])
			alloc[donor]++
			alloc[receiver]--

			if newDonor.overBudget || newReceiver.overBudget {
				return
			}
			if newDonor.commonPlaced < c.commonCount[donor] ||
				newReceiver.commonPlaced < c.commonCount[receiver] {
				return
			}
			if len(c.requestsByResidence[donor])-newDonor.accepted != 0 {
				return
			}

			deltaAccepted := newDonor.accepted + newReceiver.accepted -
				oldDonor.accepted - oldReceiver.accepted
			deltaUnderfilled := newDonor.underfilled + newReceiver.underfilled -
				oldDonor.underfilled - oldReceiver.underfilled

			if deltaAccepted < 0 {
				return
			}
			if deltaAccepted == 0 && deltaUnderfilled >= 0 {
				return
			}
			better := deltaAccepted > bestDeltaAccepted ||
				(deltaAccepted == bestDeltaAccepted && deltaUnderfilled < bestDeltaUnderfilled)
			if !better {
				return
			}

			bestDeltaAccepted = deltaAccepted
			bestDeltaUnderfilled = deltaUnderfilled
			bestHalf = half
			bestDonor = donor
		}

		for _, half := range []Block{BlockMorning, BlockAfternoon} {
			for _, donor := range c.resIDs {
				if donor == receiver {
					continue
				}
				tryMove(half, donor)
			}
		}

		if bestHalf == "" {
			return moves, false
		}

		alloc := morning
		if bestHalf == BlockAfternoon {
			alloc = afternoon
		}
		alloc[bestDonor]--
		alloc[receiver]++
		moves++
	}

	return moves, true
}

func (c *planContext) rejectedCounts(morning, afternoon map[int64]int) map[int64]int {
	out := make(map[int64]int, len(c.resIDs))
	for _, id := range c.resIDs {
		eval := c.evaluateResidence(id, morning[id], afternoon[id])
		rejected := len(c.requestsByResidence[id]) - eval.accepted
		if rejected < 0 {
			rejected = 0
		}
		out[id] = rejected
	}
	return out
}
