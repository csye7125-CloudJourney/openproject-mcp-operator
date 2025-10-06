/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0
*/

package controller

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appsv1alpha1 "github.com/gssteja/openproject-mcp-operator/api/v1alpha1"
)

// newTestScheme returns a scheme registered with both core k8s types and the
// OpenProjectMCP CRD. Shared across every test in this file.
func newTestScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(s); err != nil {
		t.Fatalf("add clientgo scheme: %v", err)
	}
	if err := appsv1alpha1.AddToScheme(s); err != nil {
		t.Fatalf("add appsv1alpha1 scheme: %v", err)
	}
	return s
}

// newAPIKeySecret returns a Secret with the api-key field populated. Used to
// satisfy the controller's secret precheck.
func newAPIKeySecret(name, namespace string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Data: map[string][]byte{
			apiKeySecretField: []byte("test-token-abc123"),
		},
	}
}

// newCR returns a fully-specified OpenProjectMCP test fixture.
func newCR(name, namespace string) *appsv1alpha1.OpenProjectMCP {
	return &appsv1alpha1.OpenProjectMCP{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Generation: 1},
		Spec: appsv1alpha1.OpenProjectMCPSpec{
			Replicas:                   2,
			Image:                      "gsst3ja/openproject-mcp:v0.1.0",
			OpenProjectURL:             "https://openproject.example.com",
			OpenProjectAPIKeySecretRef: corev1.LocalObjectReference{Name: "op-api-key"},
			KafkaBootstrap:             "kafka:9092",
		},
	}
}

func TestReconcile_NewCRCreatesChildren(t *testing.T) {
	ctx := context.Background()
	scheme := newTestScheme(t)

	cr := newCR("inst-a", "default")
	secret := newAPIKeySecret("op-api-key", "default")

	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(cr, secret).
		WithStatusSubresource(cr).
		Build()

	r := &OpenProjectMCPReconciler{Client: c, Scheme: scheme}
	_, err := r.Reconcile(ctx, reconcile.Request{
		NamespacedName: types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace},
	})
	if err != nil {
		t.Fatalf("reconcile error: %v", err)
	}

	// Deployment
	dep := &appsv1.Deployment{}
	if err := c.Get(ctx, types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace}, dep); err != nil {
		t.Fatalf("expected Deployment %q, got: %v", cr.Name, err)
	}
	if *dep.Spec.Replicas != 2 {
		t.Errorf("replicas = %d, want 2", *dep.Spec.Replicas)
	}
	if dep.Spec.Template.Spec.Containers[0].Image != cr.Spec.Image {
		t.Errorf("image = %q, want %q", dep.Spec.Template.Spec.Containers[0].Image, cr.Spec.Image)
	}
	if dep.Spec.Template.Spec.ServiceAccountName != cr.Name {
		t.Errorf("serviceAccountName = %q, want %q", dep.Spec.Template.Spec.ServiceAccountName, cr.Name)
	}
	if !hasOwnerRef(dep.OwnerReferences, cr.Name) {
		t.Errorf("Deployment missing ownerReference to %q", cr.Name)
	}

	// Service
	svc := &corev1.Service{}
	if err := c.Get(ctx, types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace}, svc); err != nil {
		t.Fatalf("expected Service %q, got: %v", cr.Name, err)
	}
	if !hasOwnerRef(svc.OwnerReferences, cr.Name) {
		t.Errorf("Service missing ownerReference to %q", cr.Name)
	}

	// ServiceAccount
	sa := &corev1.ServiceAccount{}
	if err := c.Get(ctx, types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace}, sa); err != nil {
		t.Fatalf("expected ServiceAccount %q, got: %v", cr.Name, err)
	}
	if !hasOwnerRef(sa.OwnerReferences, cr.Name) {
		t.Errorf("ServiceAccount missing ownerReference to %q", cr.Name)
	}

	// Status starts in Pending because the fake Deployment has 0 available replicas.
	got := &appsv1alpha1.OpenProjectMCP{}
	if err := c.Get(ctx, types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace}, got); err != nil {
		t.Fatalf("get CR: %v", err)
	}
	if got.Status.Phase != PhasePending {
		t.Errorf("status.phase = %q, want %q", got.Status.Phase, PhasePending)
	}
	if got.Status.ObservedGeneration != cr.Generation {
		t.Errorf("status.observedGeneration = %d, want %d", got.Status.ObservedGeneration, cr.Generation)
	}
}

// hasOwnerRef returns true when ownerRefs contain a controller-style reference
// with the given name.
func hasOwnerRef(refs []metav1.OwnerReference, name string) bool {
	for _, ref := range refs {
		if ref.Name == name {
			return true
		}
	}
	return false
}

// reconcileN runs the reconciler n times. Useful where one pass creates a child
// resource and a second pass observes status changes.
func reconcileN(t *testing.T, r *OpenProjectMCPReconciler, c client.Client, key types.NamespacedName, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if _, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: key}); err != nil {
			t.Fatalf("reconcile pass %d: %v", i, err)
		}
	}
}

func TestReconcile_SpecChangeUpdatesDeployment(t *testing.T) {
	ctx := context.Background()
	scheme := newTestScheme(t)

	cr := newCR("inst-b", "default")
	secret := newAPIKeySecret("op-api-key", "default")

	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(cr, secret).
		WithStatusSubresource(cr).
		Build()

	r := &OpenProjectMCPReconciler{Client: c, Scheme: scheme}
	key := types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace}

	// First reconcile: initial create.
	reconcileN(t, r, c, key, 1)

	// Mutate the CR: bump replicas + change image.
	live := &appsv1alpha1.OpenProjectMCP{}
	if err := c.Get(ctx, key, live); err != nil {
		t.Fatalf("get CR: %v", err)
	}
	live.Spec.Replicas = 5
	live.Spec.Image = "gsst3ja/openproject-mcp:v0.2.0"
	if err := c.Update(ctx, live); err != nil {
		t.Fatalf("update CR: %v", err)
	}

	// Second reconcile: should propagate spec changes to the Deployment.
	reconcileN(t, r, c, key, 1)

	dep := &appsv1.Deployment{}
	if err := c.Get(ctx, key, dep); err != nil {
		t.Fatalf("get Deployment: %v", err)
	}
	if *dep.Spec.Replicas != 5 {
		t.Errorf("replicas = %d, want 5 after update", *dep.Spec.Replicas)
	}
	if dep.Spec.Template.Spec.Containers[0].Image != "gsst3ja/openproject-mcp:v0.2.0" {
		t.Errorf("image not updated: got %q", dep.Spec.Template.Spec.Containers[0].Image)
	}
}

func TestReconcile_DeletedCRIsNoOp(t *testing.T) {
	ctx := context.Background()
	scheme := newTestScheme(t)

	// No CR present in the fake client. Reconcile should treat NotFound as
	// "already deleted, garbage collector handles children" and return nil.
	c := fake.NewClientBuilder().WithScheme(scheme).Build()
	r := &OpenProjectMCPReconciler{Client: c, Scheme: scheme}

	_, err := r.Reconcile(ctx, reconcile.Request{
		NamespacedName: types.NamespacedName{Name: "missing", Namespace: "default"},
	})
	if err != nil {
		t.Fatalf("reconcile of deleted CR returned error: %v", err)
	}
}

func TestReconcile_MissingSecretMarksFailed(t *testing.T) {
	ctx := context.Background()
	scheme := newTestScheme(t)

	cr := newCR("inst-c", "default")
	// Deliberately do NOT create the API-key Secret.

	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(cr).
		WithStatusSubresource(cr).
		Build()

	r := &OpenProjectMCPReconciler{Client: c, Scheme: scheme}
	_, err := r.Reconcile(ctx, reconcile.Request{
		NamespacedName: types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace},
	})
	if err == nil {
		t.Fatal("expected error when api key secret missing, got nil")
	}

	// No Deployment should have been created.
	dep := &appsv1.Deployment{}
	gerr := c.Get(ctx, types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace}, dep)
	if !apierrors.IsNotFound(gerr) {
		t.Errorf("expected Deployment to be absent, got err=%v dep=%+v", gerr, dep)
	}

	// CR phase should be Failed.
	got := &appsv1alpha1.OpenProjectMCP{}
	if gerr := c.Get(ctx, types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace}, got); gerr != nil {
		t.Fatalf("get CR: %v", gerr)
	}
	if got.Status.Phase != PhaseFailed {
		t.Errorf("status.phase = %q, want %q", got.Status.Phase, PhaseFailed)
	}
}

func TestReconcile_ReadyPhaseWhenAvailable(t *testing.T) {
	ctx := context.Background()
	scheme := newTestScheme(t)

	cr := newCR("inst-d", "default")
	cr.Spec.Replicas = 1
	secret := newAPIKeySecret("op-api-key", "default")

	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(cr, secret).
		WithStatusSubresource(cr).
		Build()

	r := &OpenProjectMCPReconciler{Client: c, Scheme: scheme}
	key := types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace}

	// First reconcile creates the Deployment with 0 available replicas.
	reconcileN(t, r, c, key, 1)

	// Simulate the Deployment becoming available - a real cluster's deployment
	// controller would do this, but the fake client doesn't ship one.
	dep := &appsv1.Deployment{}
	if err := c.Get(ctx, key, dep); err != nil {
		t.Fatalf("get Deployment: %v", err)
	}
	dep.Status.AvailableReplicas = 1
	dep.Status.ReadyReplicas = 1
	dep.Status.Replicas = 1
	if err := c.Status().Update(ctx, dep); err != nil {
		t.Fatalf("update Deployment status: %v", err)
	}

	// Second reconcile picks up the updated Deployment status and flips
	// the CR phase to Ready.
	reconcileN(t, r, c, key, 1)

	got := &appsv1alpha1.OpenProjectMCP{}
	if err := c.Get(ctx, key, got); err != nil {
		t.Fatalf("get CR: %v", err)
	}
	if got.Status.Phase != PhaseReady {
		t.Errorf("status.phase = %q, want %q", got.Status.Phase, PhaseReady)
	}
	if got.Status.AvailableReplicas != 1 {
		t.Errorf("status.availableReplicas = %d, want 1", got.Status.AvailableReplicas)
	}

	// Available condition should be True with the right reason.
	var availableTrue bool
	for _, cond := range got.Status.Conditions {
		if cond.Type == ConditionAvailable && cond.Status == metav1.ConditionTrue {
			availableTrue = true
		}
	}
	if !availableTrue {
		t.Errorf("expected Available=True condition, got %+v", got.Status.Conditions)
	}
}

func TestReconcile_IdempotentReapply(t *testing.T) {
	ctx := context.Background()
	scheme := newTestScheme(t)

	cr := newCR("inst-e", "default")
	secret := newAPIKeySecret("op-api-key", "default")

	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(cr, secret).
		WithStatusSubresource(cr).
		Build()

	r := &OpenProjectMCPReconciler{Client: c, Scheme: scheme}
	key := types.NamespacedName{Name: cr.Name, Namespace: cr.Namespace}

	// Three reconcile passes against an unchanged CR. None should error and
	// only one Deployment should exist after the dust settles.
	reconcileN(t, r, c, key, 3)

	depList := &appsv1.DeploymentList{}
	if err := c.List(ctx, depList, client.InNamespace(cr.Namespace)); err != nil {
		t.Fatalf("list deployments: %v", err)
	}
	if len(depList.Items) != 1 {
		t.Errorf("expected exactly 1 Deployment after repeated reconcile, got %d", len(depList.Items))
	}
}

// guard against the "errors" import being flagged unused if assertions on apierrors disappear.
var _ = apierrors.IsNotFound
