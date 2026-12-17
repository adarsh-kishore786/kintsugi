package internal_test

import (
	"testing"

	"github.com/adarsh-kishore786/kintsugi/tools/attack/internal"
)

func TestCheckQuotaAllowsWithinLimits(t *testing.T) {
	adm := internal.Admission{
		MaxAdmissionsPerGeneration: 2,
		MaxSuiteSize:               10,
		QuotaCounts:                internal.QuotaCountsAdmitted,
	}
	if fail := internal.CheckQuota(adm, internal.QuotaUsage{Admitted: 1, SuiteSize: 5}); fail != nil {
		t.Fatalf("unexpected failure: %+v", fail)
	}
}

func TestCheckQuotaSuiteCeiling(t *testing.T) {
	adm := internal.Admission{
		MaxAdmissionsPerGeneration: 2,
		MaxSuiteSize:               10,
		QuotaCounts:                internal.QuotaCountsAdmitted,
	}
	fail := internal.CheckQuota(adm, internal.QuotaUsage{SuiteSize: 10})
	if fail == nil || fail.Code != "quota_suite_ceiling" {
		t.Fatalf("failure = %+v, want quota_suite_ceiling", fail)
	}
}

func TestCheckQuotaAdmittedAndSubmitted(t *testing.T) {
	adm := internal.Admission{
		MaxAdmissionsPerGeneration: 2,
		MaxSuiteSize:               10,
		QuotaCounts:                internal.QuotaCountsAdmitted,
	}
	fail := internal.CheckQuota(adm, internal.QuotaUsage{Admitted: 2, Submitted: 0})
	if fail == nil || fail.Code != "quota_generation_exhausted" {
		t.Fatalf("admitted quota failure = %+v", fail)
	}

	adm.QuotaCounts = internal.QuotaCountsSubmitted
	fail = internal.CheckQuota(adm, internal.QuotaUsage{Admitted: 0, Submitted: 2})
	if fail == nil || fail.Code != "quota_generation_exhausted" {
		t.Fatalf("submitted quota failure = %+v", fail)
	}
	if fail := internal.CheckQuota(adm, internal.QuotaUsage{Admitted: 2, Submitted: 1}); fail != nil {
		t.Fatalf("submitted quota should ignore admitted count: %+v", fail)
	}
}
