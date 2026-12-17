package ent

import "time"

func (s *LoginSession) IsExpired() bool { return time.Now().After(s.ExpiresAt) }

func (s *LoginSession) IsPending() bool { return s.Status == 0 } // LoginSessionStatusPending

func (s *LoginSession) IsAuthorized() bool { return s.Status == 2 } // LoginSessionStatusAuthorized

func (o *RechargeOrder) IsPending() bool { return o.Status == 0 } // RechargeOrderStatusPending

func (o *RechargeOrder) IsPaid() bool { return o.Status == 1 } // RechargeOrderStatusPaid

func (o *RechargeOrder) IsExpired() bool { return time.Now().After(o.ExpiresAt) }

func (o *RechargeOrder) GetAmountYuan() float64 { return float64(o.AmountCents) / 100 }
