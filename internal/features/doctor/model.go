package doctor

type CheckStatus string

const (
	OK   CheckStatus = "OK"
	Warn CheckStatus = "WARN"
	Fail CheckStatus = "FAIL"
)

type CheckItem struct {
	Name   string
	Status CheckStatus
	Detail string
	Hint   string
}

type DoctorReport struct {
	OS     string
	Arch   string
	DBMode string
	Items  []CheckItem
}

func (r DoctorReport) HasFailure() bool {
	for _, item := range r.Items {
		if item.Status == Fail {
			return true
		}
	}
	return false
}
