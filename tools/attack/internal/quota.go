package internal

import "fmt"

// QuotaUsage is the current admission state before considering a proposal.
type QuotaUsage struct {
	Submitted int
	Admitted  int
	SuiteSize int
}

// QuotaFailure is one quota/capacity rejection.
type QuotaFailure struct {
	Code   string
	Detail string
}

// CheckQuota reports whether one more proposal may be admitted under the
// current admission limits. It returns nil when allowed.
func CheckQuota(adm Admission, usage QuotaUsage) *QuotaFailure {
	if usage.SuiteSize >= adm.MaxSuiteSize {
		return &QuotaFailure{
			Code:   "quota_suite_ceiling",
			Detail: fmt.Sprintf("suite size %d is at ceiling %d", usage.SuiteSize, adm.MaxSuiteSize),
		}
	}

	used := usage.Admitted
	if adm.QuotaCounts == QuotaCountsSubmitted {
		used = usage.Submitted
	}
	if used >= adm.MaxAdmissionsPerGeneration {
		return &QuotaFailure{
			Code:   "quota_generation_exhausted",
			Detail: fmt.Sprintf("generation quota used %d of %d (quota counts %s)", used, adm.MaxAdmissionsPerGeneration, adm.QuotaCounts),
		}
	}
	return nil
}
