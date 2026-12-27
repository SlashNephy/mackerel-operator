package provider

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/SlashNephy/mackerel-operator/internal/monitor"
	mackerel "github.com/mackerelio/mackerel-client-go"
)

var (
	errEmptyAPIKey      = errors.New("mackerel api key is empty")
	errNegativeIntValue = errors.New("negative integer cannot be converted to unsigned Mackerel field")
)

type MackerelProvider struct {
	client *mackerel.Client
}

var _ ExternalMonitorProvider = new(MackerelProvider)

func NewMackerelProvider(apiKey string) (*MackerelProvider, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, errEmptyAPIKey
	}

	return NewMackerelProviderWithClient(mackerel.NewClient(apiKey)), nil
}

// NewMackerelProviderWithClient returns a provider that uses an existing client,
// for example one with another base URL.
func NewMackerelProviderWithClient(client *mackerel.Client) *MackerelProvider {
	return &MackerelProvider{client: client}
}

func (p *MackerelProvider) GetExternalMonitor(ctx context.Context, id string) (*monitor.ActualExternalMonitor, error) {
	actual, err := p.client.GetMonitorContext(ctx, id)
	if err != nil {
		return nil, mapMackerelError(err)
	}

	return externalMonitorFromMackerel(actual)
}

func (p *MackerelProvider) ListExternalMonitors(ctx context.Context) ([]monitor.ActualExternalMonitor, error) {
	monitors, err := p.client.FindMonitorsContext(ctx)
	if err != nil {
		return nil, mapMackerelError(err)
	}

	actuals := make([]monitor.ActualExternalMonitor, 0, len(monitors))
	for _, m := range monitors {
		external, ok := m.(*mackerel.MonitorExternalHTTP)
		if !ok {
			continue
		}
		actuals = append(actuals, actualExternalMonitorFromMackerel(external))
	}

	return actuals, nil
}

func (p *MackerelProvider) CreateExternalMonitor(ctx context.Context, desired monitor.DesiredExternalMonitor, memo string) (*monitor.ActualExternalMonitor, error) {
	payload, err := newMackerelExternalMonitor(desired, memo)
	if err != nil {
		return nil, err
	}

	created, err := p.client.CreateMonitorContext(ctx, payload)
	if err != nil {
		return nil, mapMackerelError(err)
	}

	return externalMonitorFromMackerel(created)
}

func (p *MackerelProvider) UpdateExternalMonitor(ctx context.Context, id string, desired monitor.DesiredExternalMonitor, memo string) (*monitor.ActualExternalMonitor, error) {
	current, err := p.client.GetMonitorContext(ctx, id)
	if err != nil {
		return nil, mapMackerelError(err)
	}

	external, ok := current.(*mackerel.MonitorExternalHTTP)
	if !ok {
		return nil, fmt.Errorf("%w: expected external HTTP monitor, got %s", ErrInvalid, current.MonitorType())
	}

	payload, err := mergeMackerelExternalMonitor(external, desired, memo)
	if err != nil {
		return nil, err
	}

	updated, err := p.client.UpdateMonitorContext(ctx, id, payload)
	if err != nil {
		return nil, mapMackerelError(err)
	}

	return externalMonitorFromMackerel(updated)
}

func (p *MackerelProvider) DeleteExternalMonitor(ctx context.Context, id string) error {
	if _, err := p.client.DeleteMonitorContext(ctx, id); err != nil {
		return mapMackerelError(err)
	}

	return nil
}

func externalMonitorFromMackerel(m mackerel.Monitor) (*monitor.ActualExternalMonitor, error) {
	external, ok := m.(*mackerel.MonitorExternalHTTP)
	if !ok {
		return nil, fmt.Errorf("%w: expected external HTTP monitor, got %s", ErrInvalid, m.MonitorType())
	}

	actual := actualExternalMonitorFromMackerel(external)
	return &actual, nil
}

func actualExternalMonitorFromMackerel(m *mackerel.MonitorExternalHTTP) monitor.ActualExternalMonitor {
	return monitor.ActualExternalMonitor{
		ID:                              m.ID,
		Name:                            m.Name,
		Service:                         m.Service,
		URL:                             m.URL,
		Method:                          m.Method,
		NotificationInterval:            intPtrFromUint64(m.NotificationInterval),
		ExpectedStatusCode:              m.ExpectedStatusCode,
		ContainsString:                  m.ContainsString,
		ResponseTimeDuration:            intPtrFromUint64Ptr(m.ResponseTimeDuration),
		ResponseTimeWarning:             intPtrFromFloat64(m.ResponseTimeWarning),
		ResponseTimeCritical:            intPtrFromFloat64(m.ResponseTimeCritical),
		CertificationExpirationWarning:  intPtrFromUint64Ptr(m.CertificationExpirationWarning),
		CertificationExpirationCritical: intPtrFromUint64Ptr(m.CertificationExpirationCritical),
		IsMute:                          m.IsMute,
		FollowRedirect:                  m.FollowRedirect,
		SkipCertificateVerification:     m.SkipCertificateVerification,
		MaxCheckAttempts:                intFromUint64(m.MaxCheckAttempts),
		RequestBody:                     m.RequestBody,
		Dualstack:                       dualstackFromMackerel(m.Dualstack),
		Headers:                         headerFieldsFromMackerel(m.Headers),
		Memo:                            m.Memo,
	}
}

func newMackerelExternalMonitor(desired monitor.DesiredExternalMonitor, memo string) (*mackerel.MonitorExternalHTTP, error) {
	return mergeMackerelExternalMonitor(&mackerel.MonitorExternalHTTP{
		Type: "external",
	}, desired, memo)
}

func mergeMackerelExternalMonitor(base *mackerel.MonitorExternalHTTP, desired monitor.DesiredExternalMonitor, memo string) (*mackerel.MonitorExternalHTTP, error) {
	notificationInterval, err := uint64FromIntPtr(desired.NotificationInterval)
	if err != nil {
		return nil, err
	}
	responseTimeWarning, err := float64PtrFromIntPtr(desired.ResponseTimeWarning)
	if err != nil {
		return nil, err
	}
	responseTimeCritical, err := float64PtrFromIntPtr(desired.ResponseTimeCritical)
	if err != nil {
		return nil, err
	}
	responseTimeDuration, err := uint64PtrFromIntPtr(desired.ResponseTimeDuration)
	if err != nil {
		return nil, err
	}
	certificationExpirationWarning, err := uint64PtrFromIntPtr(desired.CertificationExpirationWarning)
	if err != nil {
		return nil, err
	}
	certificationExpirationCritical, err := uint64PtrFromIntPtr(desired.CertificationExpirationCritical)
	if err != nil {
		return nil, err
	}
	maxCheckAttempts, err := uint64FromIntPtr(&desired.MaxCheckAttempts)
	if err != nil {
		return nil, err
	}

	merged := *base
	merged.Type = "external"
	merged.Name = desired.Name
	merged.Memo = memo
	merged.NotificationInterval = notificationInterval
	merged.Method = desired.Method
	merged.URL = desired.URL
	merged.Service = desired.Service
	merged.ResponseTimeDuration = responseTimeDuration
	merged.ResponseTimeWarning = responseTimeWarning
	merged.ResponseTimeCritical = responseTimeCritical
	merged.ContainsString = desired.ContainsString
	merged.CertificationExpirationWarning = certificationExpirationWarning
	merged.CertificationExpirationCritical = certificationExpirationCritical
	merged.ExpectedStatusCode = desired.ExpectedStatusCode
	merged.IsMute = desired.IsMute
	merged.FollowRedirect = desired.FollowRedirect
	merged.SkipCertificateVerification = desired.SkipCertificateVerification
	merged.MaxCheckAttempts = maxCheckAttempts
	merged.RequestBody = desired.RequestBody
	merged.Dualstack = dualstackToMackerel(desired.Dualstack)
	// Nil means the CR does not manage headers. Leaving the field as copied
	// from base echoes the live headers back on update, and sends
	// "headers": null on create - which the API treats like an absent key,
	// so Mackerel applies its own default.
	if desired.Headers != nil {
		merged.Headers = headerFieldsToMackerel(*desired.Headers)
	}

	return &merged, nil
}

func mapMackerelError(err error) error {
	var apiErr *mackerel.APIError
	if !errors.As(err, &apiErr) {
		return err
	}

	switch apiErr.StatusCode {
	case http.StatusNotFound:
		return fmt.Errorf("%w: %w", ErrNotFound, err)
	case http.StatusTooManyRequests:
		return fmt.Errorf("%w: %w", ErrRateLimited, err)
	case http.StatusBadRequest:
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	default:
		return err
	}
}

func intPtrFromUint64(v uint64) *int {
	if v == 0 {
		return nil
	}
	if v > uint64(math.MaxInt) {
		return nil
	}

	i := int(v)
	return &i
}

func intPtrFromUint64Ptr(v *uint64) *int {
	if v == nil {
		return nil
	}
	if *v > uint64(math.MaxInt) {
		return nil
	}

	i := int(*v)
	return &i
}

func intPtrFromFloat64(v *float64) *int {
	if v == nil {
		return nil
	}

	i := int(*v)
	return &i
}

func uint64FromIntPtr(v *int) (uint64, error) {
	if v == nil {
		return 0, nil
	}
	if *v < 0 {
		return 0, fmt.Errorf("%w: %d", errNegativeIntValue, *v)
	}

	return uint64(*v), nil
}

func uint64PtrFromIntPtr(v *int) (*uint64, error) {
	if v == nil {
		return nil, nil
	}
	if *v < 0 {
		return nil, fmt.Errorf("%w: %d", errNegativeIntValue, *v)
	}

	u := uint64(*v)
	return &u, nil
}

func float64PtrFromIntPtr(v *int) (*float64, error) {
	if v == nil {
		return nil, nil
	}
	if *v < 0 {
		return nil, fmt.Errorf("%w: %d", errNegativeIntValue, *v)
	}

	f := float64(*v)
	return &f, nil
}

func intFromUint64(v uint64) int {
	// This branch is physically unreachable for maxCheckAttempts: the CRD caps
	// the value at 10 and Mackerel's own documented limit is also 10. The guard
	// is kept to satisfy the type conversion; without it a value above math.MaxInt
	// would wrap silently, producing 0 in the actual monitor and a permanent
	// desired-1-vs-actual-0 Update loop.
	if v > uint64(math.MaxInt) {
		return 0
	}

	return int(v)
}

// dualstackFromMackerel reports the raw value Mackerel holds, leaving an unset
// field empty rather than widening it to ipv4. The widening belongs to the
// comparison in internal/planner, which applies it to both sides at once.
func dualstackFromMackerel(dualstack *mackerel.Dualstack) string {
	if dualstack == nil {
		return ""
	}

	return string(*dualstack)
}

// dualstackToMackerel always returns a non-nil pointer, so every write carries
// an explicit dualstack. Mackerel keeps the stored value when the key is absent
// from a PUT, unlike the other external monitor fields, so omitting it for an
// unset CR would leave a value set elsewhere in place and the planner, which
// reads that unset CR as ipv4, would issue the same Update forever.
func dualstackToMackerel(dualstack string) *mackerel.Dualstack {
	return new(mackerel.Dualstack(monitor.NormalizeDualstack(dualstack)))
}

func headerFieldsFromMackerel(headers []mackerel.HeaderField) []monitor.HeaderField {
	converted := make([]monitor.HeaderField, 0, len(headers))
	for _, h := range headers {
		converted = append(converted, monitor.HeaderField{Name: h.Name, Value: h.Value})
	}

	return converted
}

// headerFieldsToMackerel always returns a non-nil slice. mackerel-client-go
// omits the omitempty tag on Headers so that an empty list can be sent to
// remove every header; returning nil would silently leave the live headers in
// place instead.
func headerFieldsToMackerel(headers []monitor.HeaderField) []mackerel.HeaderField {
	converted := make([]mackerel.HeaderField, 0, len(headers))
	for _, h := range headers {
		converted = append(converted, mackerel.HeaderField{Name: h.Name, Value: h.Value})
	}

	return converted
}
