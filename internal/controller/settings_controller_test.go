package controller

import (
	"context"
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	mackerelv1alpha1 "github.com/SlashNephy/mackerel-operator/api/v1alpha1"
	"github.com/SlashNephy/mackerel-operator/internal/provider"
	operatorstatus "github.com/SlashNephy/mackerel-operator/internal/status"
)

// settingsKindTest describes one Kind. Every Kind goes through the same life
// cycle against the fake API.
type settingsKindTest struct {
	name          string
	newReconciler func(ReconcilerOptions, *provider.MackerelProvider) reconcile.Reconciler
	// minimal sets only the required fields, and full sets every field. Both have
	// to use the name "example" and the namespace "default".
	minimal, full monitorObject
	// wantMinimal and wantFull are the monitors stored by the API, without the
	// keys id and memo.
	wantMinimal, wantFull map[string]any
	// drift is written over the stored monitor to simulate an edit in the web UI.
	drift map[string]any
	// minimalMarker is the ownership marker of minimal. Its hash must stay the
	// same across releases, because a changed hash updates every monitor on
	// upgrade.
	minimalMarker string
}

func queryMonitorTest() settingsKindTest {
	return settingsKindTest{
		name: "QueryMonitor",
		newReconciler: func(o ReconcilerOptions, p *provider.MackerelProvider) reconcile.Reconciler {
			return NewQueryMonitorReconciler(o, p.QueryMonitors())
		},
		minimal: &mackerelv1alpha1.QueryMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.QueryMonitorSpec{
				Query: "up", Operator: "<", Critical: new(resource.MustParse("0")),
			},
		},
		wantMinimal: map[string]any{
			"type": "query", "name": "default/example", "isMute": false,
			"query": "up", "legend": "", "operator": "<", "critical": 0.0, "evaluateBackwardMinutes": 0.0,
		},
		full: &mackerelv1alpha1.QueryMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.QueryMonitorSpec{
				Name: "Free space", Memo: "human memo", IsMute: true, NotificationInterval: new(60),
				Query: "disk_free_bytes", Legend: "{{host}}", Operator: "<",
				Warning: new(resource.MustParse("200G")), Critical: new(resource.MustParse("0.3")),
				EvaluateBackwardMinutes: 5,
			},
		},
		wantFull: map[string]any{
			"type": "query", "name": "Free space", "isMute": true, "notificationInterval": 60.0,
			"query": "disk_free_bytes", "legend": "{{host}}", "operator": "<",
			"warning": 200000000000.0, "critical": 0.3, "evaluateBackwardMinutes": 5.0,
		},
		drift:         map[string]any{"critical": 0.5},
		minimalMarker: "<!-- heritage=mackerel-operator,resource=querymonitor/default/example,owner=prod,hash=c3eb5e8 -->",
	}
}

func expressionMonitorTest() settingsKindTest {
	return settingsKindTest{
		name: "ExpressionMonitor",
		newReconciler: func(o ReconcilerOptions, p *provider.MackerelProvider) reconcile.Reconciler {
			return NewExpressionMonitorReconciler(o, p.ExpressionMonitors())
		},
		minimal: &mackerelv1alpha1.ExpressionMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.ExpressionMonitorSpec{
				Expression: "avg(role(app:web, loadavg5))", Operator: ">", Critical: new(resource.MustParse("10")),
				// Set by the default of the CRD.
				EvaluateBackwardMinutes: 2,
			},
		},
		wantMinimal: map[string]any{
			"type": "expression", "name": "default/example", "isMute": false,
			"expression": "avg(role(app:web, loadavg5))", "operator": ">", "critical": 10.0,
			"evaluateBackwardMinutes": 2.0,
		},
		full: &mackerelv1alpha1.ExpressionMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.ExpressionMonitorSpec{
				Name: "Load average", Memo: "human memo", IsMute: true, NotificationInterval: new(60),
				Expression: "avg(role(app:web, loadavg5))", Operator: ">",
				Warning: new(resource.MustParse("5.5")), Critical: new(resource.MustParse("10")),
				EvaluateBackwardMinutes: 10,
			},
		},
		wantFull: map[string]any{
			"type": "expression", "name": "Load average", "isMute": true, "notificationInterval": 60.0,
			"expression": "avg(role(app:web, loadavg5))", "operator": ">", "warning": 5.5, "critical": 10.0,
			"evaluateBackwardMinutes": 10.0,
		},
		drift:         map[string]any{"expression": "max(role(app:web, loadavg5))"},
		minimalMarker: "<!-- heritage=mackerel-operator,resource=expressionmonitor/default/example,owner=prod,hash=3a77736 -->",
	}
}

func serviceMetricMonitorTest() settingsKindTest {
	return settingsKindTest{
		name: "ServiceMetricMonitor",
		newReconciler: func(o ReconcilerOptions, p *provider.MackerelProvider) reconcile.Reconciler {
			return NewServiceMetricMonitorReconciler(o, p.ServiceMetricMonitors())
		},
		minimal: &mackerelv1alpha1.ServiceMetricMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.ServiceMetricMonitorSpec{
				Service: "app", Metric: "requests.count", Operator: "<", Duration: 1,
				MissingDurationCritical: new(30),
				// Set by the default of the CRD.
				MaxCheckAttempts: 1,
			},
		},
		wantMinimal: map[string]any{
			"type": "service", "name": "default/example", "isMute": false,
			"service": "app", "metric": "requests.count", "operator": "<", "duration": 1.0,
			"missingDurationCritical": 30.0, "maxCheckAttempts": 1.0,
		},
		full: &mackerelv1alpha1.ServiceMetricMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.ServiceMetricMonitorSpec{
				Name: "Requests", Memo: "human memo", IsMute: true, NotificationInterval: new(60),
				Service: "app", Metric: "requests.count", Operator: "<", Duration: 5,
				Warning: new(resource.MustParse("100")), Critical: new(resource.MustParse("10")),
				MaxCheckAttempts: 3, MissingDurationWarning: new(10), MissingDurationCritical: new(20),
			},
		},
		wantFull: map[string]any{
			"type": "service", "name": "Requests", "isMute": true, "notificationInterval": 60.0,
			"service": "app", "metric": "requests.count", "operator": "<", "duration": 5.0,
			"warning": 100.0, "critical": 10.0, "maxCheckAttempts": 3.0,
			"missingDurationWarning": 10.0, "missingDurationCritical": 20.0,
		},
		drift:         map[string]any{"missingDurationCritical": 60.0},
		minimalMarker: "<!-- heritage=mackerel-operator,resource=servicemetricmonitor/default/example,owner=prod,hash=372ecef -->",
	}
}

func hostMetricMonitorTest() settingsKindTest {
	return settingsKindTest{
		name: "HostMetricMonitor",
		newReconciler: func(o ReconcilerOptions, p *provider.MackerelProvider) reconcile.Reconciler {
			return NewHostMetricMonitorReconciler(o, p.HostMetricMonitors())
		},
		minimal: &mackerelv1alpha1.HostMetricMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.HostMetricMonitorSpec{
				Metric: "cpu%", Operator: ">", Critical: new(resource.MustParse("90")), Duration: 3,
				// Set by the default of the CRD.
				MaxCheckAttempts: 1,
			},
		},
		wantMinimal: map[string]any{
			"type": "host", "name": "default/example", "isMute": false,
			"metric": "cpu%", "operator": ">", "critical": 90.0, "duration": 3.0, "maxCheckAttempts": 1.0,
			"scopes": []any{}, "excludeScopes": []any{},
		},
		full: &mackerelv1alpha1.HostMetricMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.HostMetricMonitorSpec{
				Name: "CPU", Memo: "human memo", IsMute: true, NotificationInterval: new(60),
				Metric: "cpu%", Operator: ">", Duration: 5, MaxCheckAttempts: 3,
				Warning: new(resource.MustParse("80.5")), Critical: new(resource.MustParse("90")),
				Scopes: []string{"beta:web", "alpha"}, ExcludeScopes: []string{"beta:batch"},
			},
		},
		wantFull: map[string]any{
			"type": "host", "name": "CPU", "isMute": true, "notificationInterval": 60.0,
			"metric": "cpu%", "operator": ">", "warning": 80.5, "critical": 90.0,
			"duration": 5.0, "maxCheckAttempts": 3.0,
			"scopes": []any{"beta: web", "alpha"}, "excludeScopes": []any{"beta: batch"},
		},
		drift:         map[string]any{"scopes": []any{"gamma"}},
		minimalMarker: "<!-- heritage=mackerel-operator,resource=hostmetricmonitor/default/example,owner=prod,hash=cb6ede1 -->",
	}
}

func connectivityMonitorTest() settingsKindTest {
	return settingsKindTest{
		name: "ConnectivityMonitor",
		newReconciler: func(o ReconcilerOptions, p *provider.MackerelProvider) reconcile.Reconciler {
			return NewConnectivityMonitorReconciler(o, p.ConnectivityMonitors())
		},
		minimal: &mackerelv1alpha1.ConnectivityMonitor{
			Name: "example", Namespace: "default",
			// Set by the default of the CRD.
			Spec: mackerelv1alpha1.ConnectivityMonitorSpec{AlertStatusOnGone: "CRITICAL"},
		},
		wantMinimal: map[string]any{
			"type": "connectivity", "name": "default/example", "isMute": false,
			"alertStatusOnGone": "CRITICAL", "scopes": []any{}, "excludeScopes": []any{},
		},
		full: &mackerelv1alpha1.ConnectivityMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.ConnectivityMonitorSpec{
				Name: "Connectivity", Memo: "human memo", IsMute: true, NotificationInterval: new(60),
				Scopes: []string{"beta:web", "alpha"}, ExcludeScopes: []string{"beta:batch"},
				AlertStatusOnGone: "WARNING",
			},
		},
		wantFull: map[string]any{
			"type": "connectivity", "name": "Connectivity", "isMute": true, "notificationInterval": 60.0,
			"scopes": []any{"beta: web", "alpha"}, "excludeScopes": []any{"beta: batch"},
			"alertStatusOnGone": "WARNING",
		},
		drift:         map[string]any{"alertStatusOnGone": "UNKNOWN", "excludeScopes": []any{"gamma"}},
		minimalMarker: "<!-- heritage=mackerel-operator,resource=connectivitymonitor/default/example,owner=prod,hash=f4dd88b -->",
	}
}

func anomalyDetectionMonitorTest() settingsKindTest {
	return settingsKindTest{
		name: "AnomalyDetectionMonitor",
		newReconciler: func(o ReconcilerOptions, p *provider.MackerelProvider) reconcile.Reconciler {
			return NewAnomalyDetectionMonitorReconciler(o, p.AnomalyDetectionMonitors())
		},
		minimal: &mackerelv1alpha1.AnomalyDetectionMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.AnomalyDetectionMonitorSpec{
				Scopes: []string{"alpha:web"}, WarningSensitivity: "insensitive",
				// Set by the default of the CRD.
				MaxCheckAttempts: 3,
			},
		},
		wantMinimal: map[string]any{
			"type": "anomalyDetection", "name": "default/example", "isMute": false,
			"scopes": []any{"alpha: web"}, "warningSensitivity": "insensitive", "maxCheckAttempts": 3.0,
		},
		full: &mackerelv1alpha1.AnomalyDetectionMonitor{
			Name: "example", Namespace: "default",
			Spec: mackerelv1alpha1.AnomalyDetectionMonitorSpec{
				Name: "Anomaly", Memo: "human memo", IsMute: true, NotificationInterval: new(60),
				Scopes: []string{"beta:web", "alpha:web"}, WarningSensitivity: "sensitive",
				CriticalSensitivity: "normal", MaxCheckAttempts: 5,
				TrainingPeriodFrom: new(metav1.Unix(1700000000, 0)),
			},
		},
		wantFull: map[string]any{
			"type": "anomalyDetection", "name": "Anomaly", "isMute": true, "notificationInterval": 60.0,
			"scopes": []any{"beta: web", "alpha: web"}, "warningSensitivity": "sensitive",
			"criticalSensitivity": "normal", "maxCheckAttempts": 5.0, "trainingPeriodFrom": 1700000000.0,
		},
		drift:         map[string]any{"warningSensitivity": "normal"},
		minimalMarker: "<!-- heritage=mackerel-operator,resource=anomalydetectionmonitor/default/example,owner=prod,hash=193e838 -->",
	}
}

func TestAnomalyDetectionMonitor_KeepsUnmanagedTrainingPeriod(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	tt := anomalyDetectionMonitorTest()
	api, mackerelProvider := newFakeMackerel(t)
	_, reconciler := newSettingsTestReconciler(t, tt, tt.minimal, mackerelProvider)
	request := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(tt.minimal)}
	_, err := reconciler.Reconcile(ctx, request)
	require.NoError(t, err)

	api.monitors["mon-1"]["trainingPeriodFrom"] = 1700000000
	_, err = reconciler.Reconcile(ctx, request)
	require.NoError(t, err)
	assert.Equal(t, []string{"POST"}, api.writes, "an unmanaged value is not drift")

	api.monitors["mon-1"]["maxCheckAttempts"] = 9
	_, err = reconciler.Reconcile(ctx, request)
	require.NoError(t, err)
	assert.Equal(t, []string{"POST", "PUT"}, api.writes)
	assert.InDelta(t, 3, api.monitors["mon-1"]["maxCheckAttempts"], 0)
	assert.InDelta(t, 1700000000, api.monitors["mon-1"]["trainingPeriodFrom"], 0)
}

func TestSettingsReconciler(t *testing.T) {
	t.Parallel()

	tests := []settingsKindTest{
		queryMonitorTest(),
		expressionMonitorTest(),
		serviceMetricMonitorTest(),
		hostMetricMonitorTest(),
		connectivityMonitorTest(),
		anomalyDetectionMonitorTest(),
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			t.Run("minimal", func(t *testing.T) {
				t.Parallel()
				api := testMonitorLifecycle(t, tt, tt.minimal, tt.wantMinimal)
				assert.Equal(t, tt.minimalMarker, api.firstMemo)
			})
			t.Run("full", func(t *testing.T) {
				t.Parallel()
				api := testMonitorLifecycle(t, tt, tt.full, tt.wantFull)
				assert.Contains(t, api.firstMemo, "human memo\n<!-- heritage=mackerel-operator,")
			})
			t.Run("ignores monitors of other types", func(t *testing.T) {
				t.Parallel()
				testOtherTypeIsIgnored(t, tt)
			})
		})
	}
}

func testMonitorLifecycle(t *testing.T, tt settingsKindTest, cr monitorObject, want map[string]any) *fakeMackerel {
	t.Helper()

	ctx := context.Background()
	api, mackerelProvider := newFakeMackerel(t)
	k8sClient, reconciler := newSettingsTestReconciler(t, tt, cr, mackerelProvider)
	request := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(cr)}

	_, err := reconciler.Reconcile(ctx, request)
	require.NoError(t, err)
	assert.Equal(t, []string{"POST"}, api.writes)
	assert.Equal(t, want, storedSettings(t, api, "mon-1"))

	synced := cr.DeepCopyObject().(monitorObject)
	require.NoError(t, k8sClient.Get(ctx, client.ObjectKeyFromObject(cr), synced))
	assert.Equal(t, "mon-1", synced.GetMonitorStatus().MonitorID)
	assert.Len(t, synced.GetFinalizers(), 1)
	ready := meta.FindStatusCondition(synced.GetMonitorStatus().Conditions, operatorstatus.ConditionReady)
	require.NotNil(t, ready)
	assert.Equal(t, metav1.ConditionTrue, ready.Status, ready.Message)

	_, err = reconciler.Reconcile(ctx, request)
	require.NoError(t, err)
	assert.Equal(t, []string{"POST"}, api.writes, "a monitor in sync must not be written")

	maps.Copy(api.monitors["mon-1"], tt.drift)
	_, err = reconciler.Reconcile(ctx, request)
	require.NoError(t, err)
	assert.Equal(t, []string{"POST", "PUT"}, api.writes)
	assert.Equal(t, want, storedSettings(t, api, "mon-1"))

	require.NoError(t, k8sClient.Delete(ctx, synced))
	_, err = reconciler.Reconcile(ctx, request)
	require.NoError(t, err)
	assert.Empty(t, api.monitors)
	assert.True(t, client.IgnoreNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(cr), synced)) == nil)
	return api
}

func testOtherTypeIsIgnored(t *testing.T, tt settingsKindTest) {
	t.Helper()

	api, mackerelProvider := newFakeMackerel(t)
	other := map[string]any{
		"id": "other", "type": "external", "name": "default/example", "url": "https://example.com",
	}
	api.monitors["other"] = maps.Clone(other)
	_, reconciler := newSettingsTestReconciler(t, tt, tt.minimal, mackerelProvider)

	_, err := reconciler.Reconcile(context.Background(), reconcile.Request{NamespacedName: client.ObjectKeyFromObject(tt.minimal)})

	require.NoError(t, err)
	assert.Equal(t, []string{"POST"}, api.writes)
	assert.Equal(t, other, api.monitors["other"])
}

func newSettingsTestReconciler(
	t *testing.T, tt settingsKindTest, cr monitorObject, mackerelProvider *provider.MackerelProvider,
) (client.Client, reconcile.Reconciler) {
	t.Helper()

	cr = cr.DeepCopyObject().(monitorObject)
	scheme := newExternalMonitorTestScheme(t)
	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(cr).
		WithStatusSubresource(cr).
		Build()
	return k8sClient, tt.newReconciler(ReconcilerOptions{
		Client: k8sClient, Scheme: scheme, OwnerID: "prod", Policy: "sync", HashLength: 7,
	}, mackerelProvider)
}

func storedSettings(t *testing.T, api *fakeMackerel, id string) map[string]any {
	t.Helper()

	require.Contains(t, api.monitors, id)
	settings := maps.Clone(api.monitors[id])
	delete(settings, "id")
	delete(settings, "memo")
	return settings
}
