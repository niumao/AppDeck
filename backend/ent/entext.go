package ent

// Non-generated helper methods ported from the old GORM model structs.
// Kept in this file (not under ent/schema) so `go generate` never touches it.

func (a *Admin) IsActive() bool { return a.Status == 1 }

func (bp *BillingPlan) IsActive() bool { return bp.Status == 1 }

func (bs *BillingSession) IsActive() bool { return bs.EndedAt == nil }

func (bs *BillingSession) GetDurationMinutes() int {
	if bs.DurationSec <= 0 {
		return 0
	}
	return bs.DurationSec / 60
}

func (s *BillingSessionSegment) IsActive() bool { return s.EndedAt == nil }

func (p *GlobalRechargePackage) IsActive() bool { return p.Status == 1 }

func (ps *PlanSet) IsActive() bool { return ps.Status == 1 }

func (t *Tenant) IsActive() bool { return t.Status == 1 }

func (dc *DeviceClient) IsOnline() bool { return dc.Status == 1 }

func (u *User) HasValidBalance() bool { return u.BalanceCents > 0 || u.BonusBalanceCents > 0 }

func (u *User) GetTotalBalance() int { return u.BalanceCents + u.BonusBalanceCents }

func (u *User) IsActive() bool { return u.Status == 1 }
