package domain

import (
	"cmp"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
)

type LoanMethod string

const (
	LoanEqualInstallment LoanMethod = "equal_installment"
	LoanEqualPrincipal   LoanMethod = "equal_principal"
	LoanInterestOnly     LoanMethod = "interest_only"
)

func (m LoanMethod) Valid() bool {
	return m == LoanEqualInstallment || m == LoanEqualPrincipal || m == LoanInterestOnly
}

type DayCount string

const (
	Act360 DayCount = "act_360"
	Act365 DayCount = "act_365"
)

func (d DayCount) OrDefault() DayCount {
	return cmp.Or(d, Act360)
}

func (d DayCount) validate() error {
	if d.OrDefault() != Act360 && d != Act365 {
		return fmt.Errorf("无效的计息基准 %q，请选择 act_360 或 act_365", d)
	}
	return nil
}

// LoanTerms describes one loan. anchor_date/anchor_principal_cents are the
// remaining principal at that date (the first day of this terms set), so
// resetting rate or prepaying means storing a new terms row over the old one.
type LoanTerms struct {
	AccountID            string     `json:"account_id"`
	AnchorDate           string     `json:"anchor_date"`
	AnchorPrincipalCents int64      `json:"anchor_principal_cents"`
	AnnualRate           string     `json:"annual_rate"`
	Method               LoanMethod `json:"method"`
	DayCount             DayCount   `json:"day_count"`
	PaymentDay           int        `json:"payment_day"`
	RemainingPeriods     int        `json:"remaining_periods"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// LoanPeriod is one scheduled payment. BalanceCents is the balance after it.
type LoanPeriod struct {
	Number         int           `json:"period"`
	Date           string        `json:"date"`
	AnnualRate     string        `json:"annual_rate,omitempty"`
	RateSplit      bool          `json:"rate_split,omitempty"`
	PrincipalRule  PrincipalRule `json:"principal_rule,omitempty"`
	PaymentCents   int64         `json:"payment_cents"`
	PrincipalCents int64         `json:"principal_cents"`
	InterestCents  int64         `json:"interest_cents"`
	BalanceCents   int64         `json:"balance_cents"`
}

// LoanCalculation is the loan state at one date. Next is nil once paid off.
type LoanCalculation struct {
	AsOf                   string      `json:"as_of"`
	BalanceCents           int64       `json:"balance_cents"`
	PaidPeriods            int         `json:"paid_periods"`
	PaidPrincipalCents     int64       `json:"paid_principal_cents"`
	PaidInterestCents      int64       `json:"paid_interest_cents"`
	PrepaidCents           int64       `json:"prepaid_cents"`
	PaidTotalCents         int64       `json:"paid_total_cents"`
	RemainingPeriods       int         `json:"remaining_periods"`
	Next                   *LoanPeriod `json:"next_payment,omitempty"`
	RemainingInterestCents int64       `json:"remaining_interest_cents"`
}

// LoanPreview is the desktop form preview: no storage, just the schedule.
type LoanPreview struct {
	PaymentCents           int64  `json:"payment_cents"`
	LastPaymentCents       int64  `json:"last_payment_cents"`
	NextDate               string `json:"next_date"`
	LastDate               string `json:"last_date"`
	RemainingInterestCents int64  `json:"remaining_interest_cents"`
}

var loanRatePattern = regexp.MustCompile(`^\d+(\.\d+)?$`)

// loanPeriodicRate converts an annual percentage to an exact monthly or daily rate.
func loanPeriodicRate(annual string, periodsPerYear int64) (*big.Rat, error) {
	v := strings.TrimSpace(annual)
	if !loanRatePattern.MatchString(v) {
		return nil, fmt.Errorf("annual_rate %q must be a plain decimal like \"3.10\"", annual)
	}
	rate, ok := new(big.Rat).SetString(v)
	if !ok {
		return nil, fmt.Errorf("annual_rate %q is not a number", annual)
	}
	if rate.Cmp(big.NewRat(30, 1)) > 0 {
		return nil, fmt.Errorf("annual_rate %s is out of range, must be 0-30 (percent)", v)
	}
	return rate.Quo(rate, big.NewRat(100*periodsPerYear, 1)), nil
}

func validateLoanTerms(t *LoanTerms) error {
	if err := validDate(t.AnchorDate); err != nil {
		return fmt.Errorf("anchor_date: %w", err)
	}
	if t.AnchorPrincipalCents <= 0 {
		return errors.New("anchor_principal_cents must be > 0")
	}
	if _, err := loanPeriodicRate(t.AnnualRate, 12); err != nil {
		return err
	}
	if !t.Method.Valid() {
		return fmt.Errorf("method %q must be equal_installment, equal_principal or interest_only", t.Method)
	}
	if err := t.DayCount.validate(); err != nil {
		return err
	}
	if t.PaymentDay < 1 || t.PaymentDay > 31 {
		return errors.New("payment_day must be between 1 and 31")
	}
	if t.RemainingPeriods <= 0 {
		return errors.New("remaining_periods must be > 0")
	}
	return nil
}

// loanPaymentDates returns the payment dates strictly after anchor_date,
// clamping the requested payment day independently in each calendar month.
func loanPaymentDates(anchor string, day, periods int) ([]string, error) {
	start, err := time.Parse("2006-01-02", anchor)
	if err != nil {
		return nil, fmt.Errorf("anchor_date: %w", err)
	}
	month := start.Month()
	if !monthlyDate(start.Year(), month, day).After(start) {
		month++
	}
	dates := make([]string, periods)
	for i := range dates {
		dates[i] = monthlyDate(start.Year(), month+time.Month(i), day).Format("2006-01-02")
	}
	return dates, nil
}

func monthlyDate(year int, month time.Month, day int) time.Time {
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
	return time.Date(year, month, min(day, last.Day()), 0, 0, 0, 0, time.UTC)
}

// roundRatCents rounds an exact cents value to whole cents, half away from zero.
func roundRatCents(r *big.Rat) int64 {
	num := new(big.Int).Abs(r.Num())
	den := r.Denom()
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if rem.Mul(rem, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if r.Sign() < 0 {
		q.Neg(q)
	}
	return q.Int64()
}

func interestCents(balance int64, rate *big.Rat) int64 {
	return roundRatCents(new(big.Rat).Mul(new(big.Rat).SetInt64(balance), rate))
}

// installmentPayment is the standard equal-installment payment, rounded to cents.
func installmentPayment(principal int64, monthly *big.Rat, periods int) int64 {
	factor := new(big.Rat).Add(big.NewRat(1, 1), monthly)
	growth := new(big.Rat).SetInt64(1)
	for i := 0; i < periods; i++ {
		growth.Mul(growth, factor)
	}
	denom := new(big.Rat).Sub(growth, big.NewRat(1, 1))
	if denom.Sign() == 0 {
		return principal / int64(periods)
	}
	payment := new(big.Rat).SetInt64(principal)
	payment.Mul(payment, monthly)
	payment.Mul(payment, growth)
	return roundRatCents(payment.Quo(payment, denom))
}

// interestOnlySchedule accrues over (start, due] and rounds once per payment.
func interestOnlySchedule(principal int64, start string, dates []string, rate string, changes []LoanRateChange, dayCount DayCount) ([]LoanPeriod, error) {
	basis := int64(360)
	if dayCount == Act365 {
		basis = 365
	}
	daily, err := loanPeriodicRate(rate, basis)
	if err != nil {
		return nil, err
	}
	periods := make([]LoanPeriod, len(dates))
	for i, due := range dates {
		periodRate := new(big.Rat)
		split := false
		for len(changes) > 0 && changes[0].Date < due {
			change := changes[0]
			if change.Date > start {
				days := int64(daysBetween(start, change.Date))
				periodRate.Add(periodRate, new(big.Rat).Mul(daily, big.NewRat(days, 1)))
				start = change.Date
				split = true
			}
			rate = change.AnnualRate
			daily, err = loanPeriodicRate(rate, basis)
			if err != nil {
				return nil, err
			}
			changes = changes[1:]
		}
		days := int64(daysBetween(start, due))
		periodRate.Add(periodRate, new(big.Rat).Mul(daily, big.NewRat(days, 1)))
		interest := interestCents(principal, periodRate)
		periods[i] = LoanPeriod{
			Number: i + 1, Date: due, AnnualRate: rate, RateSplit: split,
			InterestCents: interest, PaymentCents: interest, BalanceCents: principal,
		}
		start = due
	}
	last := &periods[len(periods)-1]
	last.PrincipalCents = principal
	last.PaymentCents += principal
	last.BalanceCents = 0
	return periods, nil
}

// LoanSchedule returns every remaining payment from the anchor terms.
func LoanSchedule(t LoanTerms) ([]LoanPeriod, error) {
	if err := validateLoanTerms(&t); err != nil {
		return nil, err
	}
	dates, err := loanPaymentDates(t.AnchorDate, t.PaymentDay, t.RemainingPeriods)
	if err != nil {
		return nil, err
	}
	if t.Method == LoanInterestOnly {
		return interestOnlySchedule(t.AnchorPrincipalCents, t.AnchorDate, dates, t.AnnualRate, nil, t.DayCount)
	}
	monthly, err := loanPeriodicRate(t.AnnualRate, 12)
	if err != nil {
		return nil, err
	}
	n := t.RemainingPeriods
	periods := make([]LoanPeriod, 0, n)
	balance := t.AnchorPrincipalCents

	if t.Method == LoanEqualPrincipal {
		base := balance / int64(n)
		for i := 0; i < n; i++ {
			interest := interestCents(balance, monthly)
			principal := base
			if i == n-1 {
				principal = balance
			}
			balance -= principal
			periods = append(periods, LoanPeriod{
				Number:         i + 1,
				Date:           dates[i],
				AnnualRate:     t.AnnualRate,
				PaymentCents:   principal + interest,
				PrincipalCents: principal,
				InterestCents:  interest,
				BalanceCents:   balance,
			})
		}
		return periods, nil
	}

	payment := installmentPayment(t.AnchorPrincipalCents, monthly, n)
	for i := 0; i < n; i++ {
		interest := interestCents(balance, monthly)
		principal := payment - interest
		if principal < 1 {
			principal = 1
		}
		if i == n-1 || principal > balance {
			principal = balance
		}
		balance -= principal
		periods = append(periods, LoanPeriod{
			Number:         i + 1,
			Date:           dates[i],
			AnnualRate:     t.AnnualRate,
			PaymentCents:   principal + interest,
			PrincipalCents: principal,
			InterestCents:  interest,
			BalanceCents:   balance,
		})
	}
	return periods, nil
}

// LoanAt reports the balance and next payment at asOf. Payment dates on or
// before asOf count as already paid.
func LoanAt(t LoanTerms, asOf string) (*LoanCalculation, error) {
	if err := validDate(asOf); err != nil {
		return nil, fmt.Errorf("as_of: %w", err)
	}
	periods, err := LoanSchedule(t)
	if err != nil {
		return nil, err
	}
	return calculationAt(periods, asOf, t.AnchorPrincipalCents, nil), nil
}

// calculationAt treats payment dates on or before asOf as already paid.
func calculationAt(periods []LoanPeriod, asOf string, principal int64, prepayments []LoanPrepayment) *LoanCalculation {
	out := &LoanCalculation{AsOf: asOf, BalanceCents: principal, RemainingPeriods: len(periods)}
	paid := 0
	for _, p := range periods {
		if p.Date > asOf {
			out.RemainingInterestCents += p.InterestCents
			continue
		}
		paid++
		out.BalanceCents -= p.PrincipalCents
		out.PaidPrincipalCents += p.PrincipalCents
		out.PaidInterestCents += p.InterestCents
	}
	for _, prepayment := range prepayments {
		if prepayment.Date <= asOf {
			out.BalanceCents = max(0, out.BalanceCents-prepayment.AmountCents)
			out.PrepaidCents += prepayment.AmountCents
		}
	}
	out.PaidTotalCents = out.PaidPrincipalCents + out.PaidInterestCents + out.PrepaidCents
	out.PaidPeriods = paid
	out.RemainingPeriods -= paid
	if paid < len(periods) {
		next := periods[paid]
		out.Next = &next
	}
	return out
}

// PreviewLoan validates the terms and returns the numbers shown in the form.
// PaymentCents is the equal-installment payment, or the first payment for
// equal principal (LastPaymentCents carries the final one).
func PreviewLoan(t LoanTerms) (*LoanPreview, error) {
	periods, err := LoanSchedule(t)
	if err != nil {
		return nil, err
	}
	var interest int64
	for _, p := range periods {
		interest += p.InterestCents
	}
	first, last := periods[0], periods[len(periods)-1]
	return &LoanPreview{
		PaymentCents:           first.PaymentCents,
		LastPaymentCents:       last.PaymentCents,
		NextDate:               first.Date,
		LastDate:               last.Date,
		RemainingInterestCents: interest,
	}, nil
}
