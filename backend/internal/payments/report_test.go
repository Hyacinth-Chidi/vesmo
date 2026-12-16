package payments

import (
	"context"
	"errors"
	"testing"
)

// paidKorapay returns a succeeded Korapay payment made through the billing-choice flow.
func (e *tenv) paidKorapay(t *testing.T, uid int64, extToken string) Payment {
	t.Helper()
	ctx := context.Background()
	p, _, err := e.svc.StartKorapay(ctx, uid, e.pack, "", nil, extToken, false)
	if err != nil {
		t.Fatal(err)
	}
	if p, err = e.svc.settle(ctx, p.ID, Outcome{Status: "succeeded", Currency: "NGN", PaidMinor: 300000}); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReportGoogleReportsOnce(t *testing.T) {
	e, fp := playEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	p := e.paidKorapay(t, uid, "ext-1")
	for i := 0; i < 2; i++ {
		if err := e.svc.ReportGoogle(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(fp.reported) != 1 || fp.reported[0] != p.Reference {
		t.Fatalf("reported = %v", fp.reported)
	}
	if n := e.count(t, `SELECT count(*) FROM payments WHERE id=$1 AND google_reported_at IS NOT NULL`, p.ID); n != 1 {
		t.Fatal("not marked reported")
	}
}

func TestReportGoogleSkipsWithoutToken(t *testing.T) {
	e, fp := playEnv(t)
	e.paidKorapay(t, e.user(t, "a@x.com", true, false), "")
	if err := e.svc.ReportGoogle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fp.reported) != 0 {
		t.Fatalf("reported = %v", fp.reported)
	}
}

func TestReportGoogleErrorAlertsNearDeadline(t *testing.T) {
	e, fp := playEnv(t)
	uid := e.user(t, "a@x.com", true, false)
	fresh := e.paidKorapay(t, uid, "ext-1")
	old := e.paidKorapay(t, uid, "ext-2")
	if _, err := e.pool.Exec(context.Background(), `UPDATE payments SET settled_at = now() - interval '13 hours' WHERE id=$1`, old.ID); err != nil {
		t.Fatal(err)
	}
	fp.reportErr = errors.New("google says no")
	_ = e.svc.ReportGoogle(context.Background())
	if n := e.count(t, `SELECT count(*) FROM payments WHERE google_report_error LIKE '%google says no%' AND google_reported_at IS NULL`); n != 2 {
		t.Fatalf("errors recorded = %d", n)
	}
	if !e.alert.has("google-report:" + old.Reference) {
		t.Fatal("no alert near the 24 h deadline")
	}
	if e.alert.has("google-report:" + fresh.Reference) {
		t.Fatal("alerted for a fresh payment")
	}
}

func TestReportGoogleRefundAfterReverse(t *testing.T) {
	e, fp := playEnv(t)
	ctx := context.Background()
	p := e.paidKorapay(t, e.user(t, "a@x.com", true, false), "ext-1")
	if err := e.svc.ReportGoogle(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Reverse(ctx, p.ID, nil, "chargeback"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := e.svc.ReportGoogle(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(fp.refunded) != 1 || fp.refunded[0] != p.Reference {
		t.Fatalf("refunded = %v", fp.refunded)
	}
}

func TestReportGoogleReversedBeforeReport(t *testing.T) {
	e, fp := playEnv(t)
	ctx := context.Background()
	p := e.paidKorapay(t, e.user(t, "a@x.com", true, false), "ext-1")
	if err := e.svc.Reverse(ctx, p.ID, nil, "chargeback"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ReportGoogle(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fp.reported) != 1 || len(fp.refunded) != 1 {
		t.Fatalf("reported %v refunded %v", fp.reported, fp.refunded)
	}
}

func TestReportGoogleUnconfigured(t *testing.T) {
	e := newEnv(t)
	e.paidKorapay(t, e.user(t, "a@x.com", true, false), "ext-1")
	if err := e.svc.ReportGoogle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !e.alert.has("google-report-unconfigured") {
		t.Fatal("no alert while purchases wait to be reported")
	}
}
