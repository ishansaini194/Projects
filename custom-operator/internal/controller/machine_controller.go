package controller

import (
	"context"
	"errors"
	"time"

	demov1 "github.com/ishansaini194/custom-operator/api/v1"
	"github.com/ishansaini194/custom-operator/internal/cloud"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const machineFinalizer = "demo.example.com/machine-cleanup"

// Cloud defines the external cloud operations required by the controller.
type Cloud interface {
	Create(ctx context.Context, name, size, os string) (*cloud.Machine, error)
	Get(ctx context.Context, id string) (*cloud.Machine, error)
	Delete(ctx context.Context, id string) error
}

// MachineReconciler reconciles a Machine object.
type MachineReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	Cloud  Cloud
}

// +kubebuilder:rbac:groups=demo.ishan.dev,resources=machines,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=demo.ishan.dev,resources=machines/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=demo.ishan.dev,resources=machines/finalizers,verbs=update

func (r *MachineReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var m demov1.Machine
	if err := r.Get(ctx, req.NamespacedName, &m); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	// 1. Handle deletion before normal reconciliation.
	if !m.DeletionTimestamp.IsZero() {
		return r.handleDeletion(ctx, &m)
	}
	// 2. Ensure finalizer exists before creating external resources.
	if !controllerutil.ContainsFinalizer(&m, machineFinalizer) {
		controllerutil.AddFinalizer(&m, machineFinalizer)

		if err := r.Update(ctx, &m); err != nil {
			return ctrl.Result{}, err
		}
	}

	// 1. No ID recorded: create exactly once, then save the ID.
	if m.Status.MachineID == "" {
		created, err := r.Cloud.Create(ctx, m.Name, m.Spec.Size, m.Spec.OS)
		if err != nil {
			return ctrl.Result{}, err
		}

		m.Status.MachineID, m.Status.Phase = created.ID, "Pending"
		if err := r.Status().Update(ctx, &m); err != nil {
			return ctrl.Result{}, err
		}

		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}

	// 2. An ID exists: ask the cloud what is true now.
	phase, ip := "Missing", ""
	actual, err := r.Cloud.Get(ctx, m.Status.MachineID)

	switch {
	case errors.Is(err, cloud.ErrNotFound):
		m.Status.MachineID = ""
		m.Status.Phase = "Missing"
		m.Status.IP = ""
		if err := r.Status().Update(ctx, &m); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	case err != nil:
		return ctrl.Result{}, err
	default:
		ip = actual.IP
		if actual.State == "running" {
			phase = "Running"
		} else {
			phase = "Pending"
		}
	}

	// 3. Write status only if it changed.
	if m.Status.Phase != phase || m.Status.IP != ip {
		m.Status.Phase, m.Status.IP = phase, ip
		if err := r.Status().Update(ctx, &m); err != nil {
			return ctrl.Result{}, err
		}
	}

	if phase == "Pending" {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}

	return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *MachineReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&demov1.Machine{}).
		Named("machine").
		Complete(r)
}

func (r *MachineReconciler) handleDeletion(ctx context.Context, m *demov1.Machine) (ctrl.Result, error) {
	if !controllerutil.ContainsFinalizer(m, machineFinalizer) {
		return ctrl.Result{}, nil
	}

	// Delete the external machine if we have its ID.
	if id := m.Status.MachineID; id != "" {
		if err := r.Cloud.Delete(ctx, id); err != nil &&
			!errors.Is(err, cloud.ErrNotFound) {
			return ctrl.Result{}, err
		}
	}

	// External cleanup succeeded; allow Kubernetes to finish deletion.
	controllerutil.RemoveFinalizer(m, machineFinalizer)
	return ctrl.Result{}, r.Update(ctx, m)
}
