package model

import "testing"

func TestPlanPrices(t *testing.T) {
	plans := Plans()
	if len(plans) != 3 {
		t.Fatalf("plans = %d", len(plans))
	}
	if plans[0].AmountCents != 5990 || PriceText(plans[0].AmountCents) != "59.9" || FormatAlipayAmount(plans[0].AmountCents) != "59.90" {
		t.Fatalf("basic plan = %+v text %s alipay %s", plans[0], PriceText(plans[0].AmountCents), FormatAlipayAmount(plans[0].AmountCents))
	}
	if plans[1].AmountCents != 39900 || PriceText(plans[1].AmountCents) != "399" || FormatAlipayAmount(plans[1].AmountCents) != "399.00" {
		t.Fatalf("agent plan = %+v", plans[1])
	}
	if plans[2].AmountCents != 99900 || PriceText(plans[2].AmountCents) != "999" {
		t.Fatalf("manual plan = %+v", plans[2])
	}
	if _, ok := FindPlan("basic"); !ok {
		t.Fatal("missing basic plan")
	}
	if _, ok := FindPlan("nope"); ok {
		t.Fatal("unknown plan found")
	}
}

func TestParseCents(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
		ok   bool
	}{
		{raw: "59.90", want: 5990, ok: true},
		{raw: "59.9", want: 5990, ok: true},
		{raw: "399", want: 39900, ok: true},
		{raw: "399.00", want: 39900, ok: true},
		{raw: "0.01", want: 1, ok: true},
		{raw: "59.999", ok: false},
		{raw: "-1", ok: false},
		{raw: "", ok: false},
		{raw: "1.2.3", ok: false},
	}
	for _, test := range cases {
		got, err := ParseCents(test.raw)
		if test.ok {
			if err != nil || got != test.want {
				t.Fatalf("ParseCents(%q) = %d, %v; want %d", test.raw, got, err, test.want)
			}
			continue
		}
		if err == nil {
			t.Fatalf("ParseCents(%q) succeeded with %d", test.raw, got)
		}
	}
}
