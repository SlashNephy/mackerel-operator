package source

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mackerelv1alpha1 "github.com/SlashNephy/mackerel-operator/api/v1alpha1"
)

// The hash is stored in the memo of every monitor the operator owns. A changed
// value here means that upgrading the operator updates every such monitor, so
// the literals must only be edited when that is intended.
func TestExternalMonitorSource_HashIsStableAcrossReleases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		spec mackerelv1alpha1.ExternalMonitorSpec
		want string
	}{
		{
			name: "minimal",
			spec: mackerelv1alpha1.ExternalMonitorSpec{URL: "https://example.com/healthz"},
			want: "9e25b16c3b82d371d57f74c84c0bbc0a7f0bbd0b5540b686ec8e2fd9bfd13398",
		},
		{
			name: "headers removed",
			spec: mackerelv1alpha1.ExternalMonitorSpec{
				URL:     "https://example.com/healthz",
				Headers: new([]mackerelv1alpha1.HeaderField{}),
			},
			want: "9b030046fe9d999b799620f8b8cc2e718706cd593387814bda38ab97c69ac33e",
		},
		{
			name: "every field",
			spec: mackerelv1alpha1.ExternalMonitorSpec{
				Name:                            "API health",
				Service:                         "my-service",
				URL:                             "https://example.com/healthz",
				Method:                          "POST",
				NotificationInterval:            new(60),
				ExpectedStatusCode:              new(200),
				ContainsString:                  "ok",
				ResponseTimeDuration:            new(3),
				ResponseTimeWarning:             new(3000),
				ResponseTimeCritical:            new(5000),
				CertificationExpirationWarning:  new(14),
				CertificationExpirationCritical: new(7),
				IsMute:                          true,
				FollowRedirect:                  true,
				SkipCertificateVerification:     true,
				MaxCheckAttempts:                3,
				RequestBody:                     `{"probe":true}`,
				Dualstack:                       "auto",
				Headers: new([]mackerelv1alpha1.HeaderField{
					{Name: "X-Request-Source", Value: new("mackerel-operator")},
					{
						Name: "Authorization",
						ValueFrom: &mackerelv1alpha1.HeaderValueSource{
							SecretKeyRef: &mackerelv1alpha1.SecretKeySelector{Name: "api-credentials", Key: "token"},
						},
					},
				}),
				Memo: "Managed by Kubernetes",
			},
			want: "1254c5887cf291a461f798ee74ac82a68cf2b0c510a8bd88dc254c6e169e37a2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			desired, err := ExternalMonitorSource{
				OwnerID:      "prod",
				HashLength:   64,
				HeaderValues: map[string]string{"Authorization": "Bearer token"},
			}.FromExternalMonitor(&mackerelv1alpha1.ExternalMonitor{
				Name:      "api-health",
				Namespace: "default",
				Spec:      tt.spec,
			})

			require.NoError(t, err)
			assert.Equal(t, tt.want, desired.Hash)
		})
	}
}
