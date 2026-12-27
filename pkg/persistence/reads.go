package persistence

import (
	"context"
	"maps"
)

type ReadKind string

const (
	ProviderList     ReadKind = "providers"
	ModelList        ReadKind = "models"
	ApprovalList     ReadKind = "approvals"
	ActivityLinkList ReadKind = "activity_links"
	OperationList    ReadKind = "operation_history"
)

func (k ReadKind) Table() string {
	switch k {
	case ProviderList:
		return "providers"
	case ModelList:
		return "models"
	case ApprovalList:
		return "approval_previews"
	case ActivityLinkList:
		return "activity_links"
	case OperationList:
		return "operation_history"
	}
	return ""
}

type ReadDAO interface {
	SaveList(context.Context, Session, ReadKind, []Object) error
	LoadList(context.Context, Session, ReadKind) ([]Object, error)
}

func (k ReadKind) Record(v Object) Object {
	if k != ApprovalList {
		return v
	}
	a := maps.Clone(v)
	delete(a, "params")
	delete(a, "questions")
	return a
}
