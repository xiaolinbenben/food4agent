package model

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	MarketDomestic  = "domestic"
	MarketGlobal    = "global"
	CampaignPending = "pending"
	CampaignPaid    = "paid"
	ContactEmail    = "email"
	ContactPhone    = "phone"
)

// Plan 是一个可购买的 GEO 套餐。金额以分保存。
type Plan struct {
	Code        string
	Name        string
	Description string
	AmountCents int64
	Subject     string
}

// Campaign 是一次 GEO 开通。付款前是待付款，付款后由人工录入效果。
type Campaign struct {
	WikiConsent     bool
	ID              uint   `gorm:"primaryKey"`
	OwnerID         uint   `gorm:"not null;default:0;index"`
	PublicCode      string `gorm:"size:32;uniqueIndex;not null"`
	OutTradeNo      string `gorm:"size:64;uniqueIndex;not null"`
	ProductURL      string `gorm:"size:2048;not null"`
	ProductName     string `gorm:"size:80;not null;default:''"`
	Industry        string `gorm:"size:80;not null;default:''"`
	Market          string `gorm:"size:16;not null;default:''"`
	Supplement      string `gorm:"size:500;not null;default:''"`
	ContactType     string `gorm:"size:16;not null;default:''"`
	ContactValue    string `gorm:"size:80;not null;default:''"`
	PlanName        string `gorm:"not null;default:''"`
	Plan            string `gorm:"size:16;not null"`
	AmountCents     int64  `gorm:"not null"`
	Status          string `gorm:"size:16;not null"`
	AlipayTradeNo   string `gorm:"size:64;not null;default:''"`
	PaidAt          *time.Time
	AIViewCount     int64  `gorm:"not null;default:0"`
	AICitationCount int64  `gorm:"not null;default:0"`
	EffectNote      string `gorm:"size:500;not null;default:''"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func Plans() []Plan {
	return []Plan{
		{
			Code:        "basic",
			Name:        "基础效果运营",
			Description: "",
			AmountCents: 5990,
			Subject:     "EasyGEO 基础效果运营",
		},
		{
			Code:        "agent",
			Name:        "Agent 深度运营",
			Description: "自动分析等",
			AmountCents: 39900,
			Subject:     "EasyGEO Agent 深度运营",
		},
		{
			Code:        "manual",
			Name:        "人工精细运营",
			Description: "包含前面的权益，并由人工精细运营",
			AmountCents: 99900,
			Subject:     "EasyGEO 人工精细运营",
		},
	}
}

func FindPlan(code string) (Plan, bool) {
	for _, plan := range Plans() {
		if plan.Code == code {
			return plan, true
		}
	}
	return Plan{}, false
}

// PriceText 给页面展示。59.90 元显示为 59.9，整数不带小数。
func PriceText(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	whole := cents / 100
	frac := cents % 100
	if frac == 0 {
		return sign + strconv.FormatInt(whole, 10)
	}
	if frac%10 == 0 {
		return fmt.Sprintf("%s%d.%d", sign, whole, frac/10)
	}
	return fmt.Sprintf("%s%d.%02d", sign, whole, frac)
}

// FormatAlipayAmount 是支付宝要求的两位小数金额。
func FormatAlipayAmount(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// ParseCents 解析支付宝回传的金额。允许 59.9 和 59.90，不允许超过两位小数。
func ParseCents(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "+") || strings.HasPrefix(raw, "-") {
		return 0, errors.New("金额不正确")
	}
	whole, frac, hasFrac := strings.Cut(raw, ".")
	if whole == "" || strings.Contains(frac, ".") || !allDigits(whole) {
		return 0, errors.New("金额不正确")
	}
	if !hasFrac {
		frac = "00"
	} else if frac == "" || !allDigits(frac) || len(frac) > 2 {
		return 0, errors.New("金额不正确")
	} else if len(frac) == 1 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, errors.New("金额不正确")
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, errors.New("金额不正确")
	}
	if w > (math.MaxInt64-f)/100 {
		return 0, errors.New("金额不正确")
	}
	return w*100 + f, nil
}

func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
