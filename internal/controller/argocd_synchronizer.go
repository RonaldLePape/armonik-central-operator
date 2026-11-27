package controller

import "context"

type ArgoCDApplicationStatus struct {
	OperationPhase    string
	OperationRevision string
	SyncRevision      string
	Message           string
}

type ArgoCDClient interface {
	RequestSync(
		ctx context.Context,
		application string,
		revision string,
	) error

	GetStatus(
		ctx context.Context,
		application string,
	) (ArgoCDApplicationStatus, error)
}
